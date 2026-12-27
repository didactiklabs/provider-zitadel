package config

import (
	"context"
	"strings"

	"github.com/crossplane/upjet/v2/pkg/config"
)

// ExternalNameConfigs contains all external name configurations for this
// provider.
var ExternalNameConfigs = map[string]config.ExternalName{
	// Zitadel generates the IDs of these resources, for example
	// 275093844578402310.
	"zitadel_idp_github":       config.IdentifierFromProvider,
	"zitadel_idp_google":       config.IdentifierFromProvider,
	"zitadel_org_idp_github":   config.IdentifierFromProvider,
	"zitadel_org_idp_google":   config.IdentifierFromProvider,
	"zitadel_org":              config.IdentifierFromProvider,
	"zitadel_smtp_config":      config.IdentifierFromProvider,
	"zitadel_action":           config.IdentifierFromProvider,
	"zitadel_project":          config.IdentifierFromProvider,
	"zitadel_project_grant":    config.IdentifierFromProvider,
	"zitadel_application_oidc": config.IdentifierFromProvider,

	// The IDs of these resources consist of their arguments. The Terraform
	// provider joins them with an underscore.
	"zitadel_project_role":    identifierFromArguments("org_id", "project_id", "role_key"),
	"zitadel_trigger_actions": identifierFromArguments("org_id", "flow_type", "trigger_type"),
	// An organization has at most one login policy.
	"zitadel_login_policy": identifierFromArguments("org_id"),
}

// deterministicNames are the resources with an ID that is known before they are
// created. If a create call was interrupted, Crossplane can find out by itself
// whether it succeeded: it observes the resource instead of waiting for
// somebody to remove the crossplane.io/external-create-pending annotation.
var deterministicNames = []string{
	"zitadel_project_role",
	"zitadel_trigger_actions",
	"zitadel_login_policy",
}

// identifierFromArguments is for resources whose ID is made of the values of
// their arguments. The external name is the complete ID, as it is with
// config.IdentifierFromProvider. The difference is that the ID is known without
// an external name, so that a resource that exists already is observed and not
// created again, which Zitadel would refuse with an AlreadyExists error.
//
// An external name that is set is used as it is. After a change of one of the
// arguments it still names the old resource, and the provider reports that the
// argument cannot be changed, instead of abandoning the old resource.
func identifierFromArguments(arguments ...string) config.ExternalName {
	return config.NewExternalNameFrom(config.IdentifierFromProvider,
		config.WithGetIDFn(func(_ config.GetIDFn, _ context.Context, externalName string, parameters map[string]any, _ map[string]any) (string, error) {
			if externalName != "" {
				return externalName, nil
			}
			values := make([]string, len(arguments))
			for i, a := range arguments {
				v, ok := parameters[a].(string)
				if !ok || v == "" {
					// Without org_id, Zitadel uses the organization of the
					// service account, which is not known here. The empty ID
					// lets the resource be created, as before.
					return "", nil
				}
				values[i] = v
			}
			return strings.Join(values, "_"), nil
		}))
}

// ExternalNameConfigurations applies all external name configs listed in the
// table ExternalNameConfigs.
func ExternalNameConfigurations() config.ResourceOption {
	return func(r *config.Resource) {
		if e, ok := ExternalNameConfigs[r.Name]; ok {
			r.ExternalName = e
		}
	}
}

// ExternalNameConfigured returns the list of all resources whose external name
// is configured manually.
func ExternalNameConfigured() []string {
	l := make([]string, 0, len(ExternalNameConfigs))
	for name := range ExternalNameConfigs {
		// The anchors match the exact name since the format is regex.
		l = append(l, "^"+name+"$")
	}
	return l
}
