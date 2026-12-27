package config

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestIdentifierFromArguments(t *testing.T) {
	role := map[string]any{"org_id": "1", "project_id": "2", "role_key": "a_b"}
	cases := map[string]struct {
		resource     string
		externalName string
		parameters   map[string]any
		want         string
	}{
		"RoleWithoutExternalName":     {resource: "zitadel_project_role", parameters: role, want: "1_2_a_b"},
		"RoleWithExternalName":        {resource: "zitadel_project_role", externalName: "1_2_old", parameters: role, want: "1_2_old"},
		"RoleWithoutOrg":              {resource: "zitadel_project_role", parameters: map[string]any{"project_id": "2", "role_key": "a"}, want: ""},
		"RoleWithUnresolvedReference": {resource: "zitadel_project_role", parameters: map[string]any{"org_id": "1", "project_id": "", "role_key": "a"}, want: ""},
		"TriggerActions":              {resource: "zitadel_trigger_actions", parameters: map[string]any{"org_id": "1", "flow_type": "F", "trigger_type": "T"}, want: "1_F_T"},
		"LoginPolicy":                 {resource: "zitadel_login_policy", parameters: map[string]any{"org_id": "1"}, want: "1"},
		"GeneratedID":                 {resource: "zitadel_project", parameters: map[string]any{"org_id": "1", "name": "p"}, want: ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ExternalNameConfigs[tc.resource].GetIDFn(context.Background(), tc.externalName, tc.parameters, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got ID %q, want %q", got, tc.want)
			}
		})
	}
}

// The names are part of the API of the existing resources.
func TestResources(t *testing.T) {
	want := []string{
		"application.zitadel/Oidc", "idp.zitadel/InstanceGithub", "idp.zitadel/InstanceGoogle", "idp.zitadel/OrgGithub",
		"idp.zitadel/OrgGoogle", "login.zitadel/Policy", "project.zitadel/Grant", "project.zitadel/Role", "zitadel/Action",
		"zitadel/Org", "zitadel/Project", "zitadel/SmtpConfig", "zitadel/TriggerActions",
	}
	for root, p := range map[string]map[string]string{
		"didactiklabs.io": kinds(t, true), "m.didactiklabs.io": kinds(t, false),
	} {
		got := make([]string, 0, len(p))
		for k, version := range p {
			got = append(got, k)
			if version != "v1alpha1" {
				t.Errorf("%s: %s has the version %s", root, k, version)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", root, got, want)
		}
	}
	if got := GetProvider().RootGroup; got != "didactiklabs.io" {
		t.Errorf("got root group %q", got)
	}
	if got := GetProviderNamespaced().RootGroup; got != "m.didactiklabs.io" {
		t.Errorf("got namespaced root group %q", got)
	}
}

func kinds(t *testing.T, cluster bool) map[string]string {
	t.Helper()
	p := GetProviderNamespaced()
	if cluster {
		p = GetProvider()
	}
	out := map[string]string{}
	for name, r := range p.Resources {
		out[r.ShortGroup+"/"+r.Kind] = r.Version
		if !r.ShouldUseTerraformPluginSDKClient() {
			t.Errorf("%s does not use the Terraform plugin SDK client", name)
		}
		if r.UseAsync {
			t.Errorf("%s is asynchronous", name)
		}
	}
	return out
}

// The reconcilers of exactly the resources with a known ID may continue after
// an interrupted creation. For the others this would create a second one.
func TestDeterministicControllers(t *testing.T) {
	files, err := filepath.Glob("../internal/controller/*/*/*/zz_controller.go")
	if err != nil || len(files) != 2*len(ExternalNameConfigs) {
		t.Fatalf("got %d controllers, error %v", len(files), err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // A file of this repository.
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(f)
		kind := filepath.Join(filepath.Base(filepath.Dir(dir)), filepath.Base(dir))
		want := slices.Contains([]string{"project/role", "zitadel/triggeractions", "login/policy"}, kind)
		if got := strings.Contains(string(b), "managed.WithDeterministicExternalName(true)"); got != want {
			t.Errorf("%s: got deterministic %t, want %t", f, got, want)
		}
	}
}

func TestOidcLoginVersionDiff(t *testing.T) {
	custom := GetProvider().Resources["zitadel_application_oidc"].TerraformCustomDiff
	existing, created := &terraform.InstanceState{ID: "1"}, &terraform.InstanceState{}
	unknown := &terraform.ResourceAttrDiff{NewComputed: true}
	name := &terraform.ResourceAttrDiff{Old: "a", New: "b"}
	cases := map[string]struct {
		state *terraform.InstanceState
		diff  map[string]*terraform.ResourceAttrDiff
		want  []string
	}{
		"OnlyUnknown":  {existing, map[string]*terraform.ResourceAttrDiff{"login_version.#": unknown}, nil},
		"OtherChange":  {existing, map[string]*terraform.ResourceAttrDiff{"login_version.#": unknown, "name": name}, []string{"name"}},
		"RealChange":   {existing, map[string]*terraform.ResourceAttrDiff{"login_version.#": {Old: "0", New: "1"}}, []string{"login_version.#"}},
		"NotYetExists": {created, map[string]*terraform.ResourceAttrDiff{"login_version.#": unknown}, []string{"login_version.#"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := custom(&terraform.InstanceDiff{Attributes: tc.diff}, tc.state, nil)
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for k := range got.Attributes {
				keys = append(keys, k)
			}
			if !slices.Equal(keys, tc.want) {
				t.Errorf("got %v, want %v", keys, tc.want)
			}
		})
	}
	if got, err := custom(nil, existing, nil); got != nil || err != nil {
		t.Errorf("got %v, %v for no diff", got, err)
	}
}
