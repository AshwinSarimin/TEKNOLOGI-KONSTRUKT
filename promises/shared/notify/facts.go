package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// The facts of a request that make a Slack message useful on its own. They come
// only from the request object itself (spec, status, metadata): no Azure call, no
// log reading, no other API. A field that is empty is left out, never printed as
// a blank. See docs/superpowers/specs/2026-12-27-slack-request-metadata-design.md.

const maxMembersShown = 5

// requestFacts returns the lines under the root message, one per list entry.
// A kind without facts (for example StorageAccountTerraformRequest) gives none.
func requestFacts(u *unstructured.Unstructured) []string {
	switch u.GetKind() {
	case "KeyVaultRequest", "StorageAccountRequest":
		group := ""
		if create, _, _ := unstructured.NestedBool(u.Object, "spec", "createResourceGroup"); create {
			group = "new resource group"
		} else {
			group = prefixed("resource group ", specString(u, "resourceGroupName"))
		}
		return nonEmpty(joinFacts(
			prefixed("app ", specString(u, "appName")),
			specString(u, "environment"),
			specString(u, "location"),
			group,
		))
	case "NamespaceRequest":
		return nonEmpty(joinFacts(
			prefixed("namespace ", specString(u, "namespaceName")),
			specString(u, "environment"),
			prefixed("visibility ", specString(u, "networkVisibility")),
		))
	case "ResourceGroupRequest":
		// The full Azure name is derived by the pipeline; the request holds the short name.
		return nonEmpty(joinFacts(
			prefixed("resource group ", specString(u, "name")),
			specString(u, "environment"),
			specString(u, "location"),
		))
	case "TeamOnboardingRequest":
		return teamFacts(u)
	}
	return nil
}

func teamFacts(u *unstructured.Unstructured) []string {
	app := specString(u, "appName")
	team := ""
	if display := specString(u, "displayName"); display != "" && app != "" {
		team = fmt.Sprintf("Team %s (%s)", display, app)
	} else if display != "" || app != "" {
		team = "Team " + display + app
	}
	lines := nonEmpty(joinFacts(team, specString(u, "businessUnit"), specString(u, "environment"), specString(u, "location")))
	if r := teamResources(u); r != "" {
		lines = append(lines, "Resources: "+r)
	}
	members, _, _ := unstructured.NestedStringSlice(u.Object, "spec", "teamMembers")
	lines = append(lines, nonEmpty(joinFacts(
		prefixed("Product owner ", catalogName(specString(u, "productOwner"))),
		prefixed("engineering manager ", catalogName(specString(u, "engineeringManager"))),
		prefixed("members ", memberList(members)),
	))...)
	return lines
}

func teamResources(u *unstructured.Unstructured) string {
	var out []string
	flag := func(field, label string) {
		if on, _, _ := unstructured.NestedBool(u.Object, "spec", "resources", field); on {
			out = append(out, label)
		}
	}
	flag("namespace", "namespace")
	flag("keyvault", "key vault")
	flag("storageAccount", "storage account")
	flag("resourceGroup", "resource group")
	if existing, _, _ := unstructured.NestedString(u.Object, "spec", "resources", "existingResourceGroup"); existing != "" {
		out = append(out, "existing resource group "+existing)
	}
	return strings.Join(out, ", ")
}

// memberList names at most maxMembersShown people and counts the rest.
func memberList(refs []string) string {
	var names []string
	for _, r := range refs {
		if n := catalogName(r); n != "" {
			names = append(names, n)
		}
	}
	if len(names) <= maxMembersShown {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s +%d more", strings.Join(names[:maxMembersShown], ", "), len(names)-maxMembersShown)
}

// catalogName turns a catalog entity ref ("user:default/ashwin-sarimin") into its name.
func catalogName(ref string) string {
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		return ref[i+1:]
	}
	return ref
}

var backstageUserRE = regexp.MustCompile(`^backstage:user:[^/]+/(.+)$`)

// requesterName removes the "oidc:" prefix the admission policy puts on the owner,
// and shortens a Backstage user reference ("backstage:user:default/name") to the name.
func requesterName(owner string) string {
	owner = strings.TrimPrefix(owner, "oidc:")
	if m := backstageUserRE.FindStringSubmatch(owner); m != nil {
		return m[1]
	}
	return owner
}

var plannedNameRE = regexp.MustCompile(`^.+ (\S+) scheduled for provisioning$`)

// pushedDetail is the detail line of "pushed to Git": the planned name the
// pipeline wrote into status.message and how long the request took so far. A
// Team onboarding parent says how many requests it created. A message that does
// not match is left out.
func pushedDetail(u *unstructured.Unstructured, now time.Time) string {
	if u.GetKind() == "TeamOnboardingRequest" {
		children, _, _ := unstructured.NestedSlice(u.Object, "status", "children")
		if len(children) > 0 {
			return fmt.Sprintf("%d requests created", len(children))
		}
		return ""
	}
	msg, _, _ := unstructured.NestedString(u.Object, "status", "message")
	m := plannedNameRE.FindStringSubmatch(msg)
	if m == nil {
		return ""
	}
	detail := "Planned name " + m[1]
	if created := u.GetCreationTimestamp().Time; !created.IsZero() && now.After(created) {
		detail += " · " + now.Sub(created).Round(time.Second).String() + " after the request"
	}
	return detail
}

func specString(u *unstructured.Unstructured, field string) string {
	s, _, _ := unstructured.NestedString(u.Object, "spec", field)
	return s
}

// prefixed returns prefix+value, or "" when the value is empty.
func prefixed(prefix, value string) string {
	if value == "" {
		return ""
	}
	return prefix + value
}

// joinFacts joins the non-empty parts with " · ".
func joinFacts(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " · ")
}

func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}
