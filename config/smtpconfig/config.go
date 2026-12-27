// Package smtpconfig configures the zitadel_smtp_config resource.
package smtpconfig

import "github.com/crossplane/upjet/v2/pkg/config"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_smtp_config", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.ShortGroup = "zitadel"
		r.Kind = "SmtpConfig"
	})
}
