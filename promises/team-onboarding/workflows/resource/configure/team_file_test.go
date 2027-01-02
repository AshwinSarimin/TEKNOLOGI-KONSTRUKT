package main

import (
	"errors"
	"strings"
	"testing"
)

// The team definition lives in the platform-model repo (this repo), next to the
// people and groups, under the business unit it belongs to. Both stages (configure
// opens the PR, pr-watcher looks for the merged file) use teamFilePath, so the
// two cannot disagree.
func TestTeamFilePathIsUnderPlatformModelOrganization(t *testing.T) {
	cases := []struct {
		businessUnit, appName, want string
	}{
		{"product", "approval-test", "platform-model/organization/teams/product/approval-test.yaml"},
		{"platform", "kriza", "platform-model/organization/teams/platform/kriza.yaml"},
		{"research", "lab", "platform-model/organization/teams/research/lab.yaml"},
	}
	for _, c := range cases {
		req := approvalRequest()
		req.Spec.BusinessUnit = c.businessUnit
		req.Spec.AppName = c.appName
		if got := teamFilePath(req); got != c.want {
			t.Errorf("teamFilePath(%s, %s) = %q, want %q", c.businessUnit, c.appName, got, c.want)
		}
	}
}

// A failed call to GitHub ends the configure stage with an error in the Job log
// (the request gets no status: Kratix applies status only after the containers
// succeed). The line must say which step failed, which repo, and what to check.
func TestPRFailureMessageNamesStepRepoAndGrant(t *testing.T) {
	orchestrationOwner, orchestrationRepo = "Owner", "Repo"
	msg := prFailureMessage("create branch", errors.New("create branch failed (403): Resource not accessible by integration"))
	for _, want := range []string{"create branch", "Owner/Repo", "403", "installed on", "Contents and Pull requests"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not contain %q", msg, want)
		}
	}
}
