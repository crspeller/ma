package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type RunResult struct {
	TicketID      string   `json:"ticket_id"`
	WorkspacePath string   `json:"workspace_path,omitempty"`
	BranchName    string   `json:"branch_name,omitempty"`
	SessionID     string   `json:"session_id,omitempty"`
	PRURLs        []string `json:"pr_urls,omitempty"`
	AgentOutput   string   `json:"agent_output,omitempty"`
	JIRACommented bool     `json:"jira_commented,omitempty"`
	Success       bool     `json:"success"`
	Error         string   `json:"error,omitempty"`
}

func (r *RunResult) JSON() string {
	data, _ := json.MarshalIndent(r, "", "  ")
	return string(data)
}

func (r *RunResult) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Ticket:    %s\n", r.TicketID)
	fmt.Fprintf(&b, "Workspace: %s\n", r.WorkspacePath)
	fmt.Fprintf(&b, "Branch:    %s\n", r.BranchName)
	if r.SessionID != "" {
		fmt.Fprintf(&b, "Session:   %s\n", r.SessionID)
	}
	if len(r.PRURLs) > 0 {
		for _, url := range r.PRURLs {
			fmt.Fprintf(&b, "PR:        %s\n", url)
		}
	}
	if r.JIRACommented {
		b.WriteString("JIRA:      Comment posted\n")
	}
	return b.String()
}
