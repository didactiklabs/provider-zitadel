// Package applicationoidc configures the zitadel_application_oidc resource.
package applicationoidc

import (
	"github.com/crossplane/upjet/v2/pkg/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// loginVersionCount is the attribute that a Terraform diff uses for the length
// of the login_version list.
const loginVersionCount = "login_version.#"

// Configure configures individual resources by adding custom ResourceConfigurators.
func Configure(p *config.Provider) {
	p.AddResourceConfigurator("zitadel_application_oidc", func(r *config.Resource) {
		// The group and the kind are part of the API, they must not change.
		r.ShortGroup = "application.zitadel"
		r.References["project_id"] = config.Reference{
			TerraformName: "zitadel_project",
		}
		r.References["org_id"] = config.Reference{
			TerraformName: "zitadel_org",
		}
		r.TerraformCustomDiff = ignoreUnsetLoginVersion
	})
}

// ignoreUnsetLoginVersion removes a difference that no update can resolve. If
// neither the application nor the managed resource sets the login version, the
// Terraform provider leaves the computed attribute out of the state, and
// Terraform then plans it as "known after apply" forever. Without this function
// each application gets an update request at every poll.
func ignoreUnsetLoginVersion(diff *terraform.InstanceDiff, state *terraform.InstanceState, _ *terraform.ResourceConfig) (*terraform.InstanceDiff, error) {
	if diff == nil || state == nil || state.ID == "" {
		return diff, nil
	}
	if d, ok := diff.Attributes[loginVersionCount]; ok && d.NewComputed && d.Old == "" {
		delete(diff.Attributes, loginVersionCount)
	}
	return diff, nil
}
