// Package orgidpgoogle configures the zitadel_org_idp_google resource.
package orgidpgoogle

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_org_idp_google", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.Kind = "OrgGoogle"
		r.ShortGroup = "idp.zitadel"
		r.References["org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
	})
}
