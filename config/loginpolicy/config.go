// Package loginpolicy configures the zitadel_login_policy resource.
package loginpolicy

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_login_policy", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.ShortGroup = "login.zitadel"
		r.References["org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
	})
}
