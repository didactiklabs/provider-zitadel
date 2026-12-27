// Package config contains the configuration of the code generation and of the
// managed resources.
package config

import (
	_ "embed" // Embeds the documentation of the Terraform resources.
	"encoding/json"
	"fmt"
	"strings"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/crossplane/upjet/v2/pkg/pipeline/templates"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zclconf/go-cty/cty"

	"github.com/didactiklabs/provider-zitadel/config/action"
	"github.com/didactiklabs/provider-zitadel/config/applicationoidc"
	"github.com/didactiklabs/provider-zitadel/config/idpgithub"
	"github.com/didactiklabs/provider-zitadel/config/idpgoogle"
	"github.com/didactiklabs/provider-zitadel/config/loginpolicy"
	"github.com/didactiklabs/provider-zitadel/config/org"
	"github.com/didactiklabs/provider-zitadel/config/orgidpgithub"
	"github.com/didactiklabs/provider-zitadel/config/orgidpgoogle"
	"github.com/didactiklabs/provider-zitadel/config/project"
	"github.com/didactiklabs/provider-zitadel/config/projectgrant"
	"github.com/didactiklabs/provider-zitadel/config/projectrole"
	"github.com/didactiklabs/provider-zitadel/config/smtpconfig"
	"github.com/didactiklabs/provider-zitadel/config/triggeraction"
	"github.com/didactiklabs/provider-zitadel/internal/tfprovider"
)

const (
	resourcePrefix = "zitadel"
	modulePath     = "github.com/didactiklabs/provider-zitadel"

	// The groups of the resources are <short group>.<root group>, for example
	// application.zitadel.didactiklabs.io.
	rootGroupCluster    = "didactiklabs.io"
	rootGroupNamespaced = "m.didactiklabs.io"
)

//go:embed provider-metadata.yaml
var providerMetadata string

// GetProvider returns the configuration of the cluster-scoped resources.
func GetProvider() *ujconfig.Provider {
	return newProvider(rootGroupCluster)
}

// GetProviderNamespaced returns the configuration of the namespaced resources.
func GetProviderNamespaced() *ujconfig.Provider {
	return newProvider(rootGroupNamespaced,
		ujconfig.WithExampleManifestConfiguration(ujconfig.ExampleManifestConfiguration{
			ManagedResourceNamespace: "crossplane-system",
		}))
}

func newProvider(rootGroup string, opts ...ujconfig.ProviderOption) *ujconfig.Provider {
	tf := tfprovider.New()
	pc := ujconfig.NewProvider(resourceNames(tf), resourcePrefix, modulePath, []byte(providerMetadata),
		append([]ujconfig.ProviderOption{
			ujconfig.WithRootGroup(rootGroup),
			// No resource goes through the Terraform CLI.
			ujconfig.WithIncludeList([]string{}),
			ujconfig.WithTerraformPluginSDKIncludeList(ExternalNameConfigured()),
			ujconfig.WithTerraformProvider(tf),
			ujconfig.WithFeaturesPackage("internal/features"),
			ujconfig.WithBasePackages(ujconfig.BasePackages{
				APIVersion:    []string{"v1beta1"},
				ControllerMap: map[string]string{"providerconfig": ujconfig.PackageNameConfig},
			}),
			ujconfig.WithControllerTemplate(controllerTemplate()),
			ujconfig.WithDefaultResourceOptions(
				ExternalNameConfigurations(),
				synchronous(),
			),
		}, opts...)...)

	for _, configure := range []func(provider *ujconfig.Provider){
		idpgithub.Configure,
		idpgoogle.Configure,
		orgidpgithub.Configure,
		orgidpgoogle.Configure,
		org.Configure,
		action.Configure,
		smtpconfig.Configure,
		triggeraction.Configure,
		project.Configure,
		projectrole.Configure,
		projectgrant.Configure,
		applicationoidc.Configure,
		loginpolicy.Configure,
	} {
		configure(pc)
	}

	pc.ConfigureResources()
	return pc
}

// synchronous lets the reconciler wait for the API calls. They take well under
// a second, and the ID of a new resource is saved right after it was created.
// With asynchronous calls the ID, and with it the resource, is lost if the
// provider stops before the next reconcile.
func synchronous() ujconfig.ResourceOption {
	return func(r *ujconfig.Resource) {
		r.UseAsync = false
	}
}

// resourceNames returns the names of the resources in the format of "terraform
// providers schema -json", which is where upjet looks them up. It takes the
// schemas of the resources from the Terraform provider itself.
func resourceNames(p *schema.Provider) []byte {
	resources := make(map[string]*tfjson.Schema, len(p.ResourcesMap))
	for name := range p.ResourcesMap {
		resources[name] = &tfjson.Schema{Block: &tfjson.SchemaBlock{Attributes: map[string]*tfjson.SchemaAttribute{
			"id": {AttributeType: cty.String, Computed: true},
		}}}
	}
	b, err := json.Marshal(tfjson.ProviderSchemas{
		FormatVersion: "1.0",
		Schemas: map[string]*tfjson.ProviderSchema{
			"registry.terraform.io/zitadel/zitadel": {ResourceSchemas: resources},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("cannot encode the names of the Terraform resources: %v", err))
	}
	return b
}

// controllerTemplate returns upjet's template for the controllers, extended by
// an option that upjet does not offer: the reconcilers of the resources with a
// deterministic name are told so.
func controllerTemplate() string {
	const anchor = "		managed.WithPollInterval(o.PollInterval),\n"
	if strings.Count(templates.ControllerTemplate, anchor) != 1 {
		panic("upjet's controller template has changed, adapt controllerTemplate")
	}
	conditions := make([]string, len(deterministicNames))
	for i, name := range deterministicNames {
		conditions[i] = fmt.Sprintf("(eq .ResourceType %q)", name)
	}
	return strings.Replace(templates.ControllerTemplate, anchor, anchor+
		"		{{- if or "+strings.Join(conditions, " ")+" }}\n"+
		"		managed.WithDeterministicExternalName(true),\n"+
		"		{{- end }}\n", 1)
}
