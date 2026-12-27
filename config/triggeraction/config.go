// Package triggeraction configures the zitadel_trigger_actions resource.
package triggeraction

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_trigger_actions", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.ShortGroup = "zitadel"
		r.Kind = "TriggerActions"
		r.References["org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
	})
}
