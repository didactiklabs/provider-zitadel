// Package idpgithub configures the zitadel_idp_github resource.
package idpgithub

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_idp_github", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.Kind = "InstanceGithub"
		r.ShortGroup = "idp.zitadel"
	})
}
