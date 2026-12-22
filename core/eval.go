package core

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

// ReadMap reads a metadata map from an attribute expression. Adapters call it for
// every map-valued metadata attribute (azurerm tags, kubernetes annotations/labels, ...).
//
// Wrong values are reported at the value's own expression when the map is written
// as a literal `{ ... }`, otherwise at the whole expression.
//
// TODO(#5): literal fallback (per-value evaluation, local.NAME, merge()) when the
// evaluated value is unknown.
func ReadMap(runner tflint.Runner, expr hcl.Expression) (Metadata, error) {
	md := Metadata{Range: expr.Range(), Entries: map[string]Value{}}

	var val cty.Value
	if err := runner.EvaluateExpr(expr, &val, nil); err != nil {
		return md, err
	}
	if !val.IsWhollyKnown() {
		return md, nil
	}
	md.Known = true
	if val.IsNull() {
		return md, nil
	}
	if !val.Type().IsMapType() && !val.Type().IsObjectType() {
		return md, fmt.Errorf("%s: expected a map, got %s", expr.Range(), val.Type().FriendlyName())
	}

	valueRanges := literalValueRanges(expr)
	for it := val.ElementIterator(); it.Next(); {
		k, v := it.Element()
		key := k.AsString()
		s, err := convert.Convert(v, cty.String)
		if err != nil || s.IsNull() {
			s = cty.StringVal("")
		}
		r, ok := valueRanges[key]
		if !ok {
			r = expr.Range()
		}
		md.Entries[key] = Value{Value: s.AsString(), Range: r}
	}
	return md, nil
}

// literalValueRanges maps each statically known key of a literal map expression to
// the range of its value expression.
func literalValueRanges(expr hcl.Expression) map[string]hcl.Range {
	ranges := map[string]hcl.Range{}
	pairs, diags := hcl.ExprMap(expr)
	if diags.HasErrors() {
		return ranges
	}
	for _, p := range pairs {
		k, diags := p.Key.Value(nil)
		if diags.HasErrors() || !k.Type().Equals(cty.String) || !k.IsKnown() || k.IsNull() {
			continue
		}
		ranges[k.AsString()] = p.Value.Range()
	}
	return ranges
}
