package main

import (
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// reqWithSpec builds a request of a kind with the given spec (values as in the
// promises/*/example-request.yaml files).
func reqWithSpec(kind, name string, spec map[string]interface{}) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "marketplace.kratix.io/v1alpha1",
		"kind":       kind,
		"metadata":   map[string]interface{}{"name": name, "namespace": hubNamespace},
		"spec":       spec,
	}}
}

func TestRequestFactsPerKind(t *testing.T) {
	cases := []struct {
		name string
		req  *unstructured.Unstructured
		want []string
	}{
		{"key vault with an existing group",
			reqWithSpec("KeyVaultRequest", "app-a-dev-kv", map[string]interface{}{
				"appName": "app-a", "environment": "dev", "location": "westeurope",
				"resourceGroupName": "teknologi-eur1-prd-platform-rg", "createResourceGroup": false,
			}),
			[]string{"app app-a · dev · westeurope · resource group teknologi-eur1-prd-platform-rg"}},
		{"storage account with a new group",
			reqWithSpec("StorageAccountRequest", "kriza-dev-sa", map[string]interface{}{
				"appName": "kriza", "environment": "dev", "location": "westeurope",
				"resourceGroupName": "teknologi-eur1-dev-kriza-rg", "createResourceGroup": true,
			}),
			[]string{"app kriza · dev · westeurope · new resource group"}},
		{"namespace",
			reqWithSpec("NamespaceRequest", "app-a-dev-ns", map[string]interface{}{
				"namespaceName": "app-a-dev", "environment": "dev", "networkVisibility": "private",
			}),
			[]string{"namespace app-a-dev · dev · visibility private"}},
		{"resource group",
			reqWithSpec("ResourceGroupRequest", "platform-dev-rg", map[string]interface{}{
				"name": "platform", "environment": "dev", "location": "westeurope",
			}),
			[]string{"resource group platform · dev · westeurope"}},
		{"team onboarding",
			reqWithSpec("TeamOnboardingRequest", "kriza-dev-onboarding", map[string]interface{}{
				"appName": "kriza", "displayName": "Kriza", "businessUnit": "platform",
				"environment": "dev", "location": "westeurope",
				"productOwner": "user:default/jane-doe", "engineeringManager": "user:default/sam-lee",
				"teamMembers": []interface{}{"user:default/ashwin-sarimin", "user:default/jane-doe"},
				"resources": map[string]interface{}{
					"namespace": true, "resourceGroup": true, "keyvault": true, "storageAccount": true,
				},
			}),
			[]string{
				"Team Kriza (kriza) · platform · dev · westeurope",
				"Resources: namespace, key vault, storage account, resource group",
				"Product owner jane-doe · engineering manager sam-lee · members ashwin-sarimin, jane-doe",
			}},
		{"team onboarding with an existing group and no people",
			reqWithSpec("TeamOnboardingRequest", "app-b-dev-onboarding", map[string]interface{}{
				"appName": "app-b", "displayName": "App B Team", "businessUnit": "product",
				"environment": "dev", "location": "westeurope",
				"resources": map[string]interface{}{
					"namespace": true, "existingResourceGroup": "teknologi-eur1-dev-platform-rg",
				},
			}),
			[]string{
				"Team App B Team (app-b) · product · dev · westeurope",
				"Resources: namespace, existing resource group teknologi-eur1-dev-platform-rg",
			}},
		{"a kind without facts gives none",
			reqWithSpec("StorageAccountTerraformRequest", "x", map[string]interface{}{"name": "x"}),
			nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := requestFacts(c.req)
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Fatalf("facts:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestRequestFactsLeaveEmptyFieldsOut(t *testing.T) {
	// Only the app and the environment are set: no blanks, no "<nil>", no stray separators.
	req := reqWithSpec("KeyVaultRequest", "k", map[string]interface{}{"appName": "app-a", "environment": "dev"})
	got := requestFacts(req)
	if len(got) != 1 || got[0] != "app app-a · dev" {
		t.Fatalf("facts: %q", got)
	}
	// No spec at all.
	empty := &unstructured.Unstructured{Object: map[string]interface{}{"kind": "NamespaceRequest"}}
	if got := requestFacts(empty); len(got) != 0 {
		t.Fatalf("a request without spec gives no facts: %q", got)
	}
	empty.Object["kind"] = "TeamOnboardingRequest"
	if got := requestFacts(empty); len(got) != 0 {
		t.Fatalf("a team without spec gives no facts: %q", got)
	}
}

func TestMemberListShowsFiveAndCountsTheRest(t *testing.T) {
	var refs []interface{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		refs = append(refs, "user:default/"+n)
	}
	req := reqWithSpec("TeamOnboardingRequest", "t", map[string]interface{}{"teamMembers": refs})
	facts := requestFacts(req)
	if len(facts) != 1 || facts[0] != "members a, b, c, d, e +3 more" {
		t.Fatalf("facts: %q", facts)
	}
	// Exactly five: no "+0 more".
	if got := memberList([]string{"u/a", "u/b", "u/c", "u/d", "u/e"}); got != "a, b, c, d, e" {
		t.Fatalf("five members: %q", got)
	}
}

func TestRootTextRemovesOidcPrefixAndKeepsItShort(t *testing.T) {
	for _, req := range []*unstructured.Unstructured{
		reqWithSpec("KeyVaultRequest", "kriza-dev-kv", map[string]interface{}{
			"appName": "kriza", "environment": "dev", "location": "westeurope", "resourceGroupName": "teknologi-eur1-dev-kriza-rg",
		}),
		reqWithSpec("NamespaceRequest", "a-dev-ns", map[string]interface{}{"namespaceName": "a-dev", "environment": "dev", "networkVisibility": "private"}),
		reqWithSpec("ResourceGroupRequest", "a-dev-rg", map[string]interface{}{"name": "a", "environment": "dev", "location": "westeurope"}),
	} {
		got := buildRootText(req.GetKind(), req.GetName(), "oidc:a@b.nl", "platform", requestFacts(req)...)
		if strings.Contains(got, "oidc:") || !strings.Contains(got, "Requested by a@b.nl (platform)") {
			t.Fatalf("requester: %q", got)
		}
		if n := len(strings.Split(got, "\n")); n > 3 {
			t.Fatalf("%s root has %d lines, want at most 3:\n%s", req.GetKind(), n, got)
		}
	}
	// A Team onboarding root is the longest: five lines at most, even with many members.
	var refs []interface{}
	for i := 0; i < 20; i++ {
		refs = append(refs, "user:default/member-with-a-long-name")
	}
	team := reqWithSpec("TeamOnboardingRequest", "t", map[string]interface{}{
		"appName": "kriza", "displayName": "Kriza", "businessUnit": "platform", "environment": "dev", "location": "westeurope",
		"productOwner": "user:default/jane-doe", "engineeringManager": "user:default/sam-lee", "teamMembers": refs,
		"resources": map[string]interface{}{"namespace": true, "resourceGroup": true, "keyvault": true, "storageAccount": true},
	})
	got := buildRootText(team.GetKind(), team.GetName(), "oidc:a@b.nl", "platform", requestFacts(team)...)
	if n := len(strings.Split(got, "\n")); n > 5 {
		t.Fatalf("team root has %d lines, want at most 5:\n%s", n, got)
	}
	if len(got) > 600 {
		t.Fatalf("team root is %d characters, want at most 600", len(got))
	}
}

func TestRequesterNameShortensBackstageUsers(t *testing.T) {
	for owner, want := range map[string]string{
		"oidc:a@b.nl":                           "a@b.nl",
		"a@b.nl":                                "a@b.nl",
		"backstage:user:default/ashwin-sarimin": "ashwin-sarimin",
		"backstage:user:other/x":                "x",
		"backstage:group:default/team":          "backstage:group:default/team",
		"":                                      "",
	} {
		if got := requesterName(owner); got != want {
			t.Errorf("requesterName(%q) = %q, want %q", owner, got, want)
		}
	}
}

func TestApprovalTextShowsTheShortRequester(t *testing.T) {
	for owner, want := range map[string]string{
		"oidc:a@b.nl":                           "Requested by a@b.nl\n",
		"backstage:user:default/ashwin-sarimin": "Requested by ashwin-sarimin\n",
	} {
		if got := buildApprovalText("crew-dev-onboarding", owner, "https://example.test/pull/1"); !strings.Contains(got, want) {
			t.Errorf("owner %q: %q does not contain %q", owner, got, want)
		}
	}
}

func TestRootTextWithoutRequesterOrBusinessUnit(t *testing.T) {
	if got := buildRootText("NamespaceRequest", "n", "", ""); strings.Contains(got, "Requested by") || strings.Contains(got, "()") {
		t.Fatalf("both empty: %q", got)
	}
	if got := buildRootText("NamespaceRequest", "n", "oidc:a@b.nl", ""); !strings.HasSuffix(got, "Requested by a@b.nl") {
		t.Fatalf("no business unit: %q", got)
	}
	if got := buildRootText("NamespaceRequest", "n", "", "platform"); !strings.HasSuffix(got, "Business unit platform") {
		t.Fatalf("no requester: %q", got)
	}
}

func TestPushedDetail(t *testing.T) {
	created := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	now := created.Add(2*time.Minute + 52*time.Second)
	withMessage := func(kind, msg string) *unstructured.Unstructured {
		u := reqWithSpec(kind, "x", nil)
		u.SetCreationTimestamp(metav1.NewTime(created))
		_ = unstructured.SetNestedField(u.Object, msg, "status", "message")
		return u
	}
	cases := []struct {
		name string
		req  *unstructured.Unstructured
		want string
	}{
		{"key vault", withMessage("KeyVaultRequest", "KeyVault kvkrizadev6ad235d395 scheduled for provisioning"),
			"Planned name kvkrizadev6ad235d395 · 2m52s after the request"},
		{"resource group (two words before the name)", withMessage("ResourceGroupRequest", "Resource group teknologi-eur1-dev-kriza-rg scheduled for provisioning"),
			"Planned name teknologi-eur1-dev-kriza-rg · 2m52s after the request"},
		{"namespace", withMessage("NamespaceRequest", "Namespace kriza-dev scheduled for provisioning"),
			"Planned name kriza-dev · 2m52s after the request"},
		{"a message that does not match is left out", withMessage("KeyVaultRequest", "something else"), ""},
		{"no message", reqWithSpec("KeyVaultRequest", "x", nil), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := pushedDetail(c.req, now); got != c.want {
				t.Fatalf("pushedDetail = %q, want %q", got, c.want)
			}
		})
	}

	// Without a creation time the planned name stays, the duration is left out.
	noTime := reqWithSpec("KeyVaultRequest", "x", nil)
	_ = unstructured.SetNestedField(noTime.Object, "KeyVault kv1 scheduled for provisioning", "status", "message")
	if got := pushedDetail(noTime, now); got != "Planned name kv1" {
		t.Fatalf("no creation time: %q", got)
	}

	// A Team onboarding parent counts its children; none yet says nothing.
	team := reqWithSpec("TeamOnboardingRequest", "t", nil)
	if got := pushedDetail(team, now); got != "" {
		t.Fatalf("team without children: %q", got)
	}
	_ = unstructured.SetNestedSlice(team.Object, []interface{}{
		map[string]interface{}{"name": "a"}, map[string]interface{}{"name": "b"},
		map[string]interface{}{"name": "c"}, map[string]interface{}{"name": "d"},
	}, "status", "children")
	if got := pushedDetail(team, now); got != "4 requests created" {
		t.Fatalf("team with four children: %q", got)
	}
}
