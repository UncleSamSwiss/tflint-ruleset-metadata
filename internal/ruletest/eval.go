package ruletest

import (
	"github.com/hashicorp/hcl/v2"
	"github.com/terraform-linters/tflint-plugin-sdk/helper"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	yaml "github.com/zclconf/go-cty-yaml"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
	"github.com/zclconf/go-cty/cty/gocty"
)

// Functions are the Terraform functions available to expressions in rule tests.
// Add more here when a test needs them.
var Functions = map[string]function.Function{
	"merge":      stdlib.MergeFunc,
	"jsondecode": stdlib.JSONDecodeFunc,
	"yamlencode": yaml.YAMLEncodeFunc,
}

// runner wraps helper.Runner so that evaluation behaves like TFLint's:
//
//   - `local.NAME` evaluates (helper.Runner has no locals)
//   - the Functions above are available (helper.Runner has none)
//   - a variable without a default is unknown, and any value that is not wholly
//     known is returned as entirely unknown. That is the worst case seen from TFLint
//     (one unknown element makes the whole map unknown), so it exercises the
//     literal fallback.
type runner struct {
	*helper.Runner
	ctx *hcl.EvalContext
}

func newRunner(base *helper.Runner) (*runner, error) {
	files, err := base.GetFiles()
	if err != nil {
		return nil, err
	}

	vars := map[string]cty.Value{}
	locals := map[string]hcl.Expression{}
	schema := &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{
		{Type: "variable", LabelNames: []string{"name"}},
		{Type: "locals"},
	}}
	for _, f := range files {
		content, _, diags := f.Body.PartialContent(schema)
		if diags.HasErrors() {
			return nil, diags
		}
		for _, b := range content.Blocks {
			switch b.Type {
			case "variable":
				attrs, _ := b.Body.JustAttributes()
				vars[b.Labels[0]] = cty.DynamicVal
				if def, ok := attrs["default"]; ok {
					v, diags := def.Expr.Value(nil)
					if diags.HasErrors() {
						return nil, diags
					}
					vars[b.Labels[0]] = v
				}
			case "locals":
				attrs, diags := b.Body.JustAttributes()
				if diags.HasErrors() {
					return nil, diags
				}
				for name, a := range attrs {
					locals[name] = a.Expr
				}
			}
		}
	}

	ctx := &hcl.EvalContext{Functions: Functions, Variables: map[string]cty.Value{"var": cty.ObjectVal(vars)}}
	// Locals may refer to each other: evaluate in rounds until nothing changes.
	// Locals that never evaluate stay unknown.
	values := map[string]cty.Value{}
	for name := range locals {
		values[name] = cty.DynamicVal
	}
	for range len(locals) + 1 {
		ctx.Variables["local"] = cty.ObjectVal(values)
		next := map[string]cty.Value{}
		for name, expr := range locals {
			v, diags := expr.Value(ctx)
			if diags.HasErrors() {
				v = cty.DynamicVal
			}
			next[name] = v
		}
		values = next
	}
	ctx.Variables["local"] = cty.ObjectVal(values)

	return &runner{Runner: base, ctx: ctx}, nil
}

// EvaluateExpr supports the targets the rules use: *cty.Value and Go values gocty can decode.
func (r *runner) EvaluateExpr(expr hcl.Expression, target any, opts *tflint.EvaluateExprOption) error {
	val, diags := expr.Value(r.ctx)
	if diags.HasErrors() {
		return diags
	}
	if !val.IsWhollyKnown() {
		val = cty.DynamicVal
	}
	if opts != nil && opts.WantType != nil {
		var err error
		if val, err = convert.Convert(val, *opts.WantType); err != nil {
			return err
		}
	}
	if p, ok := target.(*cty.Value); ok {
		*p = val
		return nil
	}
	if !val.IsKnown() {
		return tflint.ErrUnknownValue
	}
	return gocty.FromCtyValue(val, target)
}
