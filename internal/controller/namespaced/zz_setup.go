// SPDX-FileCopyrightText: 2024 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/upjet/v2/pkg/controller"

	oidc "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/application/oidc"
	instancegithub "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/idp/instancegithub"
	instancegoogle "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/idp/instancegoogle"
	orggithub "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/idp/orggithub"
	orggoogle "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/idp/orggoogle"
	policy "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/login/policy"
	grant "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/project/grant"
	role "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/project/role"
	providerconfig "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/providerconfig"
	action "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/zitadel/action"
	org "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/zitadel/org"
	project "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/zitadel/project"
	smtpconfig "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/zitadel/smtpconfig"
	triggeractions "github.com/didactiklabs/provider-zitadel/internal/controller/namespaced/zitadel/triggeractions"
)

// Setup creates all controllers with the supplied logger and adds them to
// the supplied manager.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		oidc.Setup,
		instancegithub.Setup,
		instancegoogle.Setup,
		orggithub.Setup,
		orggoogle.Setup,
		policy.Setup,
		grant.Setup,
		role.Setup,
		providerconfig.Setup,
		action.Setup,
		org.Setup,
		project.Setup,
		smtpconfig.Setup,
		triggeractions.Setup,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupGated creates all controllers with the supplied logger and adds them to
// the supplied manager gated.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		oidc.SetupGated,
		instancegithub.SetupGated,
		instancegoogle.SetupGated,
		orggithub.SetupGated,
		orggoogle.SetupGated,
		policy.SetupGated,
		grant.SetupGated,
		role.SetupGated,
		providerconfig.SetupGated,
		action.SetupGated,
		org.SetupGated,
		project.SetupGated,
		smtpconfig.SetupGated,
		triggeractions.SetupGated,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupWebhookWithManager registers conversion webhooks for all resource kinds in the group.
func SetupWebhookWithManager(mgr ctrl.Manager) error {
	for _, setup := range []func(ctrl.Manager) error{
		oidc.SetupWebhookWithManager,
		instancegithub.SetupWebhookWithManager,
		instancegoogle.SetupWebhookWithManager,
		orggithub.SetupWebhookWithManager,
		orggoogle.SetupWebhookWithManager,
		policy.SetupWebhookWithManager,
		grant.SetupWebhookWithManager,
		role.SetupWebhookWithManager,
		providerconfig.SetupWebhookWithManager,
		action.SetupWebhookWithManager,
		org.SetupWebhookWithManager,
		project.SetupWebhookWithManager,
		smtpconfig.SetupWebhookWithManager,
		triggeractions.SetupWebhookWithManager,
	} {
		if err := setup(mgr); err != nil {
			return err
		}
	}
	return nil
}
