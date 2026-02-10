package main

import (
	"strings"
	"testing"
)

func TestRunResult_JSON(t *testing.T) {
	r := &RunResult{
		TicketID:      "MM-100",
		WorkspacePath: "/tmp/ws/MM-100",
		BranchName:    "MM-100-fix",
		PRURLs:        []string{"https://github.com/org/repo/pull/1"},
		Success:       true,
	}
	j := r.JSON()
	if !strings.Contains(j, `"ticket_id": "MM-100"`) {
		t.Errorf("expected ticket_id in JSON, got:\n%s", j)
	}
	if !strings.Contains(j, `"pr_urls"`) {
		t.Errorf("expected pr_urls in JSON, got:\n%s", j)
	}
	if !strings.Contains(j, `"success": true`) {
		t.Errorf("expected success in JSON, got:\n%s", j)
	}
}

func TestRunResult_JSON_OmitsEmpty(t *testing.T) {
	r := &RunResult{
		TicketID:      "MM-200",
		WorkspacePath: "/tmp/ws/MM-200",
		BranchName:    "MM-200-fix",
		Success:       false,
	}
	j := r.JSON()
	if strings.Contains(j, `"session_id"`) {
		t.Errorf("expected session_id to be omitted when empty, got:\n%s", j)
	}
	if strings.Contains(j, `"pr_urls"`) {
		t.Errorf("expected pr_urls to be omitted when nil, got:\n%s", j)
	}
}

func TestRunResult_Summary(t *testing.T) {
	r := &RunResult{
		TicketID:      "MM-100",
		WorkspacePath: "/tmp/ws/MM-100",
		BranchName:    "MM-100-fix",
		SessionID:     "sess-1",
		PRURLs:        []string{"https://github.com/org/repo/pull/1"},
		JIRACommented: true,
	}
	s := r.Summary()
	if !strings.Contains(s, "MM-100") {
		t.Errorf("expected ticket ID in summary, got:\n%s", s)
	}
	if !strings.Contains(s, "sess-1") {
		t.Errorf("expected session ID in summary, got:\n%s", s)
	}
	if !strings.Contains(s, "pull/1") {
		t.Errorf("expected PR URL in summary, got:\n%s", s)
	}
	if !strings.Contains(s, "Comment posted") {
		t.Errorf("expected JIRA comment status in summary, got:\n%s", s)
	}
}

func TestRunResult_Summary_Minimal(t *testing.T) {
	r := &RunResult{
		TicketID:      "MM-200",
		WorkspacePath: "/tmp/ws/MM-200",
		BranchName:    "MM-200-branch",
	}
	s := r.Summary()
	if !strings.Contains(s, "MM-200") {
		t.Errorf("expected ticket ID, got:\n%s", s)
	}
	if strings.Contains(s, "Session") {
		t.Errorf("expected no session line when empty, got:\n%s", s)
	}
	if strings.Contains(s, "PR:") {
		t.Errorf("expected no PR line when empty, got:\n%s", s)
	}
	if strings.Contains(s, "JIRA") {
		t.Errorf("expected no JIRA line when not commented, got:\n%s", s)
	}
}

func TestRunResult_JSON_WithError(t *testing.T) {
	r := &RunResult{
		TicketID: "MM-300",
		Success:  false,
		Error:    "agent crashed",
	}
	j := r.JSON()
	if !strings.Contains(j, `"error": "agent crashed"`) {
		t.Errorf("expected error field in JSON, got:\n%s", j)
	}
	if !strings.Contains(j, `"success": false`) {
		t.Errorf("expected success=false in JSON, got:\n%s", j)
	}
}

func TestRunResult_JSON_ErrorOmittedWhenEmpty(t *testing.T) {
	r := &RunResult{
		TicketID: "MM-400",
		Success:  true,
	}
	j := r.JSON()
	if strings.Contains(j, `"error"`) {
		t.Errorf("expected error to be omitted when empty, got:\n%s", j)
	}
}
