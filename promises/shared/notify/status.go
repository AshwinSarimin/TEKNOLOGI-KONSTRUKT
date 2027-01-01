package main

import (
	"fmt"
	"strings"
)

// The status vocabulary shared by Slack and Headlamp (see
// docs/superpowers/specs/2026-12-27-watchers-slack-threads-design.md).
// The Headlamp plugin has the same words; a test compares them (plan PR 4).
const (
	statusReceived           = "received"
	statusRunning            = "running"
	statusWaitingForApproval = "waiting for approval"
	statusStuck              = "stuck"
	statusFailed             = "failed"
	statusPushedToGit        = "pushed to Git"
	statusLive               = "live"
)

var statusIcons = map[string]string{
	statusReceived:           "📥",
	statusRunning:            "⚙️",
	statusWaitingForApproval: "⏳",
	statusStuck:              "⚠️",
	statusFailed:             "❌",
	statusPushedToGit:        "📦",
	statusLive:               "🚀",
}

// statusReply is the text of one reply in a request thread.
func statusReply(status, detail string) string {
	text := fmt.Sprintf("%s *%s*", statusIcons[status], status)
	if detail != "" {
		text += "\n" + detail
	}
	return text
}

// buildRootText is the root message of a request thread in platform-requests:
// kind and name, who asked, then the facts lines of the request (facts.go).
// Empty parts are left out.
func buildRootText(kind, name, owner, businessUnit string, facts ...string) string {
	lines := []string{fmt.Sprintf("%s *%s*: `%s`", statusIcons[statusReceived], kind, name)}
	requester := requesterName(owner)
	switch {
	case requester != "" && businessUnit != "":
		lines = append(lines, fmt.Sprintf("Requested by %s (%s)", requester, businessUnit))
	case requester != "":
		lines = append(lines, "Requested by "+requester)
	case businessUnit != "":
		lines = append(lines, "Business unit "+businessUnit)
	}
	return strings.Join(append(lines, facts...), "\n")
}

// buildApprovalText is the message in platform-approvals for an approval PR.
func buildApprovalText(name, owner, prURL string) string {
	return fmt.Sprintf("%s *Approval needed* for `%s`\nRequested by %s\n<%s|Review the pull request>",
		statusIcons[statusWaitingForApproval], name, requesterName(owner), prURL)
}
