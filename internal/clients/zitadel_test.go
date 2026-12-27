package clients

import (
	"context"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	apiscluster "github.com/didactiklabs/provider-zitadel/apis/cluster"
	clusterv1beta1 "github.com/didactiklabs/provider-zitadel/apis/cluster/v1beta1"
	clusterproject "github.com/didactiklabs/provider-zitadel/apis/cluster/zitadel/v1alpha1"
	apisnamespaced "github.com/didactiklabs/provider-zitadel/apis/namespaced"
	namespacedv1beta1 "github.com/didactiklabs/provider-zitadel/apis/namespaced/v1beta1"
	namespacedproject "github.com/didactiklabs/provider-zitadel/apis/namespaced/zitadel/v1alpha1"
	"github.com/didactiklabs/provider-zitadel/internal/tfprovider"
)

type fakeSessions struct{ got tfprovider.Credentials }

func (f *fakeSessions) Get(_ context.Context, c tfprovider.Credentials) (*tfprovider.Session, error) {
	f.got = c
	return &tfprovider.Session{}, nil
}

func secret(ns, domain string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "creds"},
		Data:       map[string][]byte{"k": []byte(`{"domain":"` + domain + `","access_token":"t"}`)},
	}
}

func selectors(ns string) xpv2.CommonCredentialSelectors {
	return xpv2.CommonCredentialSelectors{SecretRef: &xpv2.SecretKeySelector{
		SecretReference: xpv2.SecretReference{Namespace: ns, Name: "creds"}, Key: "k",
	}}
}

func TestTerraformSetupBuilder(t *testing.T) {
	s := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, apiscluster.AddToScheme, apisnamespaced.AddToScheme} {
		if err := add(s); err != nil {
			t.Fatal(err)
		}
	}
	kube := fake.NewClientBuilder().WithScheme(s).WithObjects(
		secret("sys", "sys.example"), secret("team", "team.example"),
		&clusterv1beta1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "default"}, Spec: clusterv1beta1.ProviderConfigSpec{
			Credentials: clusterv1beta1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: selectors("sys")}}},
		&namespacedv1beta1.ClusterProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "default"}, Spec: namespacedv1beta1.ProviderConfigSpec{
			Credentials: namespacedv1beta1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: selectors("sys")}}},
		// It refers to a secret of another namespace.
		&namespacedv1beta1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: "team"}, Spec: namespacedv1beta1.ProviderConfigSpec{
			Credentials: namespacedv1beta1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: selectors("sys")}}},
	).Build()

	cluster := &clusterproject.Project{ObjectMeta: metav1.ObjectMeta{Name: "p", UID: "1"}}
	cluster.SetProviderConfigReference(&xpv2.Reference{Name: "default"})
	namespaced := func(kind, name string) *namespacedproject.Project {
		p := &namespacedproject.Project{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "team", UID: "2"}}
		p.SetProviderConfigReference(&xpv2.ProviderConfigReference{Kind: kind, Name: name})
		return p
	}
	cases := map[string]struct {
		mg         resource.Managed
		wantDomain string
		wantErr    string
	}{
		"Cluster":                    {mg: cluster, wantDomain: "sys.example"},
		"ClusterNoRef":               {mg: &clusterproject.Project{}, wantErr: errNoProviderConfig},
		"NamespacedCluster":          {mg: namespaced("ClusterProviderConfig", "default"), wantDomain: "sys.example"},
		"NamespacedOwnNamespaceOnly": {mg: namespaced("ProviderConfig", "default"), wantDomain: "team.example"},
		"NamespacedMissing":          {mg: namespaced("ProviderConfig", "other"), wantErr: errGetProviderConfig},
		"NamespacedUnknownKind":      {mg: namespaced("X", "default"), wantErr: "unknown ProviderConfig kind"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sessions := &fakeSessions{}
			setup, err := TerraformSetupBuilder(sessions)(context.Background(), kube, tc.mg)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got error %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := setup.Meta.(*tfprovider.Session); !ok || sessions.got.Domain != tc.wantDomain {
				t.Errorf("got %T for %q, want a session for %q", setup.Meta, sessions.got.Domain, tc.wantDomain)
			}
		})
	}
}
