// Command tflint-ruleset-metadata is a TFLint plugin that requires specific metadata
// entries (AWS and Azure tags, Kubernetes annotations and labels) on Terraform resources.
package main

import (
	"github.com/terraform-linters/tflint-plugin-sdk/plugin"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/aws"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/azurerm"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/kubectl"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/kubernetes"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
)

// version is overridden at release time via -ldflags.
var version = "0.1.0"

func main() {
	plugin.Serve(&plugin.ServeOpts{
		RuleSet: core.NewRuleSet(version,
			// One line per rule; new adapters are registered here.
			aws.NewTagsRule(),
			azurerm.NewTagsRule(),
			kubernetes.NewAnnotationsRule(),
			kubernetes.NewLabelsRule(),
			kubectl.NewAnnotationsRule(),
			kubectl.NewLabelsRule(),
		),
	})
}
