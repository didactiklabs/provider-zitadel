// Package projectgrant configures the zitadel_project_grant resource.
package projectgrant

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_project_grant", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.ShortGroup = "project.zitadel"
		r.References["project_id"] = config.Reference{
			TerraformName: "zitadel_project",
		}
		r.References["org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
		r.References["granted_org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
	})
}
