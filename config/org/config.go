// Package org configures the zitadel_org resource.
package org

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_org", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.ShortGroup = "zitadel"
	})
}
