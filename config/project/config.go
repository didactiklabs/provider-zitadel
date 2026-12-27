// Package project configures the zitadel_project resource.
package project

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_project", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.ShortGroup = "zitadel"
		r.References["org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
	})
}
