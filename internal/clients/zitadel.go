// Package clients configures the external clients of the managed resources from
// their ProviderConfigs.
package clients

import (
	"context"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/terraform"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterv1beta1 "github.com/didactiklabs/provider-zitadel/apis/cluster/v1beta1"
	namespacedv1beta1 "github.com/didactiklabs/provider-zitadel/apis/namespaced/v1beta1"
	"github.com/didactiklabs/provider-zitadel/internal/tfprovider"
)

const (
	errNoProviderConfig   = "no providerConfigRef provided"
	errGetProviderConfig  = "cannot get referenced ProviderConfig"
	errTrackUsage         = "cannot track ProviderConfig usage"
	errExtractCredentials = "cannot extract credentials"
	errParseCredentials   = "cannot parse the zitadel credentials"
)

// SessionGetter returns the session for the given credentials.
type SessionGetter interface {
	Get(ctx context.Context, c tfprovider.Credentials) (*tfprovider.Session, error)
}

// TerraformSetupBuilder returns the function that configures the Terraform
// resources with the session for the ProviderConfig of a managed resource.
func TerraformSetupBuilder(sessions SessionGetter) terraform.SetupFn {
	return func(ctx context.Context, c client.Client, mg resource.Managed) (terraform.Setup, error) {
		spec, err := resolveProviderConfig(ctx, c, mg)
		if err != nil {
			return terraform.Setup{}, err
		}
		data, err := resource.CommonCredentialExtractor(ctx, spec.Credentials.Source, c, spec.Credentials.CommonCredentialSelectors)
		if err != nil {
			return terraform.Setup{}, errors.Wrap(err, errExtractCredentials)
		}
		creds, err := tfprovider.ParseCredentials(data)
		if err != nil {
			return terraform.Setup{}, errors.Wrap(err, errParseCredentials)
		}
		session, err := sessions.Get(ctx, creds)
		if err != nil {
			return terraform.Setup{}, err
		}
		return terraform.Setup{Meta: session}, nil
	}
}

func resolveProviderConfig(ctx context.Context, c client.Client, mg resource.Managed) (*namespacedv1beta1.ProviderConfigSpec, error) {
	switch mg := mg.(type) {
	case resource.LegacyManaged: //nolint:staticcheck // The interface of the cluster-scoped managed resources.
		return resolveCluster(ctx, c, mg)
	case resource.ModernManaged:
		return resolveNamespaced(ctx, c, mg)
	default:
		return nil, errors.Errorf("%T is not a managed resource", mg)
	}
}

// resolveCluster resolves the ProviderConfig of a cluster-scoped resource.
func resolveCluster(ctx context.Context, c client.Client, mg resource.LegacyManaged) (*namespacedv1beta1.ProviderConfigSpec, error) { //nolint:staticcheck // See above.
	ref := mg.GetProviderConfigReference()
	if ref == nil {
		return nil, errors.New(errNoProviderConfig)
	}
	pc := &clusterv1beta1.ProviderConfig{}
	if err := c.Get(ctx, types.NamespacedName{Name: ref.Name}, pc); err != nil {
		return nil, errors.Wrap(err, errGetProviderConfig)
	}
	t := resource.NewLegacyProviderConfigUsageTracker(c, &clusterv1beta1.ProviderConfigUsage{})
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}
	return &namespacedv1beta1.ProviderConfigSpec{Credentials: namespacedv1beta1.ProviderCredentials(pc.Spec.Credentials)}, nil
}

// resolveNamespaced resolves the ProviderConfig or ClusterProviderConfig of a
// namespaced resource.
func resolveNamespaced(ctx context.Context, c client.Client, mg resource.ModernManaged) (*namespacedv1beta1.ProviderConfigSpec, error) {
	ref := mg.GetProviderConfigReference()
	if ref == nil {
		return nil, errors.New(errNoProviderConfig)
	}
	var spec namespacedv1beta1.ProviderConfigSpec
	switch ref.Kind {
	case namespacedv1beta1.ProviderConfigKind:
		pc := &namespacedv1beta1.ProviderConfig{}
		if err := c.Get(ctx, types.NamespacedName{Name: ref.Name, Namespace: mg.GetNamespace()}, pc); err != nil {
			return nil, errors.Wrap(err, errGetProviderConfig)
		}
		spec = *pc.Spec.DeepCopy()
		// A namespaced ProviderConfig must not reach into other namespaces.
		if spec.Credentials.SecretRef != nil {
			spec.Credentials.SecretRef.Namespace = mg.GetNamespace()
		}
	case namespacedv1beta1.ClusterProviderConfigKind:
		pc := &namespacedv1beta1.ClusterProviderConfig{}
		if err := c.Get(ctx, types.NamespacedName{Name: ref.Name}, pc); err != nil {
			return nil, errors.Wrap(err, errGetProviderConfig)
		}
		spec = pc.Spec
	default:
		return nil, errors.Errorf("unknown ProviderConfig kind %q", ref.Kind)
	}
	t := resource.NewProviderConfigUsageTracker(c, &namespacedv1beta1.ProviderConfigUsage{})
	if err := t.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackUsage)
	}
	return &spec, nil
}
