// Package orgidpgithub configures the zitadel_org_idp_github resource.
package orgidpgithub

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_org_idp_github", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.Kind = "OrgGithub"
		r.ShortGroup = "idp.zitadel"
		r.References["org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
	})
}
