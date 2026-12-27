// Package tfprovider runs the resources of the Zitadel Terraform provider
// inside of the Crossplane provider's process, without the Terraform CLI.
package tfprovider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/action"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/application_oidc"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/helper"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/idp_github"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/idp_google"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/login_policy"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/org"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/org_idp_github"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/org_idp_google"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/project"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/project_grant"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/project_role"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/smtp_config"
	"github.com/zitadel/terraform-provider-zitadel/v2/zitadel/trigger_actions"
)

// New returns a Terraform provider with the resources that this Crossplane
// provider supports. Its resources expect a *Session as provider metadata.
//
// The resources are listed here instead of using the Terraform provider's own
// list, so that the other resources and their dependencies are not linked in.
func New() *schema.Provider {
	info := routerClientInfo()
	resources := map[string]*schema.Resource{
		"zitadel_action":           action.GetResource(),
		"zitadel_application_oidc": application_oidc.GetResource(),
		"zitadel_idp_github":       idp_github.GetResource(),
		"zitadel_idp_google":       idp_google.GetResource(),
		"zitadel_login_policy":     login_policy.GetResource(),
		"zitadel_org":              org.GetResource(),
		"zitadel_org_idp_github":   org_idp_github.GetResource(),
		"zitadel_org_idp_google":   org_idp_google.GetResource(),
		"zitadel_project":          project.GetResource(),
		"zitadel_project_grant":    project_grant.GetResource(),
		"zitadel_project_role":     project_role.GetResource(),
		"zitadel_smtp_config":      smtp_config.GetResource(),
		"zitadel_trigger_actions":  trigger_actions.GetResource(),
	}
	for _, r := range resources {
		r.CreateContext = inSession(info, r.CreateContext)
		r.ReadContext = inSession(info, r.ReadContext)
		r.UpdateContext = inSession(info, r.UpdateContext)
		r.DeleteContext = inSession(info, r.DeleteContext)
	}
	return &schema.Provider{ResourcesMap: resources}
}

// inSession lets the operation use the session it gets as provider metadata.
func inSession[F ~func(context.Context, *schema.ResourceData, any) diag.Diagnostics](info *helper.ClientInfo, op F) F {
	if op == nil {
		return nil
	}
	return func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		s, ok := meta.(*Session)
		if !ok || s == nil {
			return diag.Errorf("the provider metadata is a %T and not a Zitadel session", meta)
		}
		return op(withSession(ctx, s), d, info)
	}
}
