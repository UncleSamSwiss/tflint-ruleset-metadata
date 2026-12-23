package core

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

// ReadMap reads a metadata map from an attribute expression. Adapters call it for
// every map-valued metadata attribute (azurerm tags, kubernetes annotations/labels, ...).
// It is ReadMapAt without a path.
func ReadMap(runner tflint.Runner, expr hcl.Expression) (Metadata, error) {
	return ReadMapAt(runner, expr)
}

// ReadMapAt reads the metadata map found at path inside the value of expr, e.g.
// ReadMapAt(runner, manifest, "metadata", "annotations") for kubernetes_manifest.
//
// The evaluated value is used first. Where TFLint can't evaluate a part of it
// (it's unknown without a plan), the literal fallback looks at the expression instead,
// at every level of path:
//
//   - a literal `{ ... }` map: each value is evaluated on its own
//   - `local.NAME`: the local's expression, found in the module's files
//   - `merge(a, b, ...)`: the arguments' fallbacks combined in order, later ones win
//
// What still can't be determined is recorded in the result: Value.Unknown for an
// entry whose value is unknown, Metadata.Incomplete when unknown parts could supply
// keys that aren't in Entries. Match turns those into Unresolved findings.
//
// Wrong values are reported at the value's own expression when it's written as a
// literal in expr, otherwise at the enclosing expression (e.g. `local.tags`): issues
// always point into the resource being checked. A key in path that is absent from
// fully known metadata gives empty, complete Metadata, reported at the nearest
// enclosing expression.
//
// A level that is known not to be a map (e.g. `metadata = "x"`) makes the Metadata
// Invalid: a Violation, reported once at that value, like a kubectl yaml_body with
// several documents.
func ReadMapAt(runner tflint.Runner, expr hcl.Expression, path ...string) (Metadata, error) {
	r := &resolver{runner: runner, visiting: map[string]bool{}}
	n := &node{expr: expr, rng: expr.Range()}
	md := Metadata{Range: expr.Range(), Entries: map[string]Value{}}

	// An open level makes everything below it Incomplete: an unknown part, e.g. a
	// later merge() argument, could replace the whole child (merge() is shallow).
	var m *mapView
	for depth := 0; ; depth++ {
		var err error
		if m, err = r.asMap(n); err != nil {
			return md, err
		}
		switch {
		case m.unknown:
			md.Incomplete = true
			return md, nil
		case !m.isMap:
			md.Invalid = notAMap(path[:depth], n.val)
			return md, nil
		}
		md.Incomplete = md.Incomplete || m.open
		if depth == len(path) {
			break
		}
		child, ok := m.fields[path[depth]]
		if !ok {
			return md, nil
		}
		n = child
		md.Range = child.rng
	}

	for key, child := range m.fields {
		v, err := r.asString(child)
		if err != nil {
			return md, err
		}
		md.Entries[key] = v
	}
	return md, nil
}

// node is one (sub-)value of a metadata expression, resolved lazily.
type node struct {
	// expr is the expression the node stands for; nil for nodes taken from a value.
	expr hcl.Expression
	// rng is where issues about this node are reported.
	rng hcl.Range
	// pinned keeps rng for all descendants: the node's expression lives outside the
	// resource (e.g. in a locals block), so issues stay at the reference.
	pinned bool

	resolved bool
	// val is the evaluated value; cty.DynamicVal when it couldn't be evaluated.
	val cty.Value
	// structure is the literal fallback, when val isn't wholly known.
	structure *mapView
}

// mapView is what is known about a map-valued node.
type mapView struct {
	// unknown: nothing at all is known, not even whether it's a map.
	unknown bool
	// isMap: the node is a map (or object, or null, which counts as empty).
	isMap  bool
	fields map[string]*node
	// open: unknown parts could add keys that aren't in fields.
	open bool
}

type resolver struct {
	runner tflint.Runner
	// locals maps each local's name to its expression, read on first use.
	locals map[string]hcl.Expression
	// visiting guards against cycles between locals.
	visiting map[string]bool
}

func (r *resolver) child(parent *node, expr hcl.Expression) *node {
	c := &node{expr: expr, rng: parent.rng, pinned: parent.pinned}
	if !parent.pinned && expr != nil {
		c.rng = expr.Range()
	}
	return c
}

func (r *resolver) resolve(n *node) error {
	if n.resolved {
		return nil
	}
	n.resolved = true
	if n.expr == nil {
		return nil
	}
	val, err := Evaluate(r.runner, n.expr)
	if err != nil {
		return err
	}
	n.val = val
	if val.IsWhollyKnown() {
		return nil
	}
	s, err := r.fallback(n)
	if err != nil {
		return err
	}
	n.structure = s
	return nil
}

// Evaluate evaluates expr the way metadata is read: a value TFLint can't determine
// statically (unknown, unevaluable, or sensitive) is cty.DynamicVal, and a null
// value is a null cty.Value. Other errors are returned.
func Evaluate(runner tflint.Runner, expr hcl.Expression) (cty.Value, error) {
	var val cty.Value
	err := runner.EvaluateExpr(expr, &val, nil)
	switch {
	case err == nil:
		return val, nil
	case errors.Is(err, tflint.ErrUnknownValue), errors.Is(err, tflint.ErrUnevaluable), errors.Is(err, tflint.ErrSensitive):
		return cty.DynamicVal, nil
	case errors.Is(err, tflint.ErrNullValue):
		return cty.NullVal(cty.DynamicPseudoType), nil
	default:
		return cty.NilVal, err
	}
}

// fallback looks at the expression of a node whose value isn't wholly known.
// It returns nil when the expression gives nothing away.
func (r *resolver) fallback(n *node) (*mapView, error) {
	if pairs, diags := hcl.ExprMap(n.expr); !diags.HasErrors() {
		return r.literalMap(n, pairs)
	}
	if t, diags := hcl.AbsTraversalForExpr(n.expr); !diags.HasErrors() && t.RootName() == "local" {
		return r.local(n, t)
	}
	if fc, ok := n.expr.(*hclsyntax.FunctionCallExpr); ok && fc.ExpandFinal {
		return nil, nil // merge(list...): the arguments aren't known statically
	}
	if call, diags := hcl.ExprCall(n.expr); !diags.HasErrors() && call.Name == "merge" {
		return r.merge(n, call.Arguments)
	}
	return nil, nil
}

// merge combines the arguments' views in order: later arguments win, like merge().
// An argument nothing is known about could supply any key, but doesn't hide the
// keys before it (ADR-0002: a known value followed by an unknown argument is
// trusted, whether it passes or is a Violation).
func (r *resolver) merge(n *node, args []hcl.Expression) (*mapView, error) {
	m := &mapView{isMap: true, fields: map[string]*node{}}
	for _, arg := range args {
		a, err := r.asMap(r.child(n, arg))
		if err != nil {
			return nil, err
		}
		if !a.isMap {
			// Unknown, or not a map (TFLint reports that itself).
			m.open = true
			continue
		}
		for k, v := range a.fields {
			m.fields[k] = v
		}
		m.open = m.open || a.open
	}
	return m, nil
}

// local follows `local.NAME`, and further attribute or key steps, to the local's
// expression in the module's files.
func (r *resolver) local(n *node, t hcl.Traversal) (*mapView, error) {
	if len(t) < 2 {
		return nil, nil
	}
	attr, ok := t[1].(hcl.TraverseAttr)
	if !ok || r.visiting[attr.Name] {
		return nil, nil
	}
	expr, err := r.findLocal(attr.Name)
	if err != nil || expr == nil {
		return nil, err
	}
	r.visiting[attr.Name] = true
	defer delete(r.visiting, attr.Name)

	cur := &node{expr: expr, rng: n.rng, pinned: true}
	// open: a level passed on the way is open, so an unknown part could replace
	// what the traversal finds below it (merge() is shallow).
	open := false
	for _, step := range t[2:] {
		var key string
		switch s := step.(type) {
		case hcl.TraverseAttr:
			key = s.Name
		case hcl.TraverseIndex:
			if !s.Key.Type().Equals(cty.String) || !s.Key.IsKnown() || s.Key.IsNull() {
				return nil, nil
			}
			key = s.Key.AsString()
		default:
			return nil, nil
		}
		m, err := r.asMap(cur)
		if err != nil || !m.isMap {
			return nil, err
		}
		open = open || m.open
		next, ok := m.fields[key]
		if !ok {
			return nil, nil
		}
		cur = next
	}
	m, err := r.asMap(cur)
	if err != nil || !open || m.unknown || !m.isMap || m.open {
		return m, err
	}
	// Copy: the view of cur may be shared with other references.
	return &mapView{isMap: true, fields: m.fields, open: true}, nil
}

// findLocal returns the expression of local NAME, or nil if there is none.
func (r *resolver) findLocal(name string) (hcl.Expression, error) {
	if r.locals == nil {
		files, err := r.runner.GetFiles()
		if err != nil {
			return nil, err
		}
		r.locals = map[string]hcl.Expression{}
		schema := &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "locals"}}}
		for _, f := range files {
			content, _, diags := f.Body.PartialContent(schema)
			if diags.HasErrors() {
				continue
			}
			for _, b := range content.Blocks {
				attrs, _ := b.Body.JustAttributes()
				for k, a := range attrs {
					r.locals[k] = a.Expr
				}
			}
		}
	}
	return r.locals[name], nil
}

func (r *resolver) literalMap(n *node, pairs []hcl.KeyValuePair) (*mapView, error) {
	m := &mapView{isMap: true, fields: map[string]*node{}}
	for _, p := range pairs {
		// Literal and bare-word keys evaluate without context; TFLint couldn't
		// evaluate a bare word on its own (it would be a variable reference).
		k, diags := p.Key.Value(nil)
		if diags.HasErrors() {
			var err error
			if k, err = Evaluate(r.runner, p.Key); err != nil {
				return nil, err
			}
		}
		k, cerr := convert.Convert(k, cty.String)
		if cerr != nil || !k.IsKnown() || k.IsNull() {
			m.open = true
			continue
		}
		m.fields[k.AsString()] = r.child(n, p.Value)
	}
	return m, nil
}

// asMap describes n as a map.
func (r *resolver) asMap(n *node) (*mapView, error) {
	if err := r.resolve(n); err != nil {
		return nil, err
	}
	if n.structure != nil {
		return n.structure, nil
	}
	val := n.val
	if !val.IsKnown() {
		return &mapView{unknown: true}, nil
	}
	m := &mapView{isMap: true, fields: map[string]*node{}}
	if val.IsNull() {
		return m, nil
	}
	if !val.Type().IsMapType() && !val.Type().IsObjectType() {
		return &mapView{}, nil
	}
	// Keep the literal value expressions, so nested levels still report precisely.
	exprs := map[string]hcl.Expression{}
	if n.expr != nil {
		exprs = literalValues(n.expr)
	}
	for it := val.ElementIterator(); it.Next(); {
		k, v := it.Element()
		key := k.AsString()
		c := &node{rng: n.rng, pinned: n.pinned}
		if e, ok := exprs[key]; ok {
			c = r.child(n, e)
		}
		c.resolved, c.val = true, v
		m.fields[key] = c
	}
	return m, nil
}

// asString reads n as a metadata value.
func (r *resolver) asString(n *node) (Value, error) {
	if err := r.resolve(n); err != nil {
		return Value{}, err
	}
	if !n.val.IsWhollyKnown() {
		return Value{Unknown: true, Range: n.rng}, nil
	}
	s, err := convert.Convert(n.val, cty.String)
	if err != nil || s.IsNull() {
		s = cty.StringVal("")
	}
	return Value{Value: s.AsString(), Range: n.rng}, nil
}

// notAMap is the Invalid message for a value at path that is known not to be a map.
func notAMap(path []string, val cty.Value) string {
	what := "the value"
	if len(path) > 0 {
		what = fmt.Sprintf("%q", strings.Join(path, "."))
	}
	return fmt.Sprintf("%s must be a map, got %s", what, val.Type().FriendlyName())
}

// literalValues maps each statically known key of a literal map expression to its
// value expression.
func literalValues(expr hcl.Expression) map[string]hcl.Expression {
	values := map[string]hcl.Expression{}
	pairs, diags := hcl.ExprMap(expr)
	if diags.HasErrors() {
		return values
	}
	for _, p := range pairs {
		k, diags := p.Key.Value(nil)
		if diags.HasErrors() || !k.Type().Equals(cty.String) || !k.IsKnown() || k.IsNull() {
			continue
		}
		values[k.AsString()] = p.Value
	}
	return values
}
