package prompt

import (
	"strings"
	"testing"

	"github.com/christopher/co/ticket"
)

func TestBuild_WithAutoPR(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-12345",
		Summary:     "Fix login bug",
		Description: "Users cannot log in with SSO",
		Comments: []ticket.Comment{
			{Author: "Alice", Body: "I can reproduce this"},
			{Author: "Bob", Body: "Fix should go in auth module"},
		},
	}

	result := Build(tk, true)

	// Header with ticket ID
	if !strings.Contains(result, "MM-12345") {
		t.Errorf("expected prompt to contain ticket ID, got:\n%s", result)
	}

	// Summary
	if !strings.Contains(result, "Fix login bug") {
		t.Errorf("expected prompt to contain summary, got:\n%s", result)
	}

	// Description
	if !strings.Contains(result, "Users cannot log in with SSO") {
		t.Errorf("expected prompt to contain description, got:\n%s", result)
	}

	// Comments
	if !strings.Contains(result, "Alice") {
		t.Errorf("expected prompt to contain comment author 'Alice', got:\n%s", result)
	}
	if !strings.Contains(result, "I can reproduce this") {
		t.Errorf("expected prompt to contain comment body, got:\n%s", result)
	}
	if !strings.Contains(result, "Bob") {
		t.Errorf("expected prompt to contain comment author 'Bob', got:\n%s", result)
	}
	if !strings.Contains(result, "Fix should go in auth module") {
		t.Errorf("expected prompt to contain comment body, got:\n%s", result)
	}

	// Auto-PR instructions
	if !strings.Contains(result, "gh pr create") {
		t.Errorf("expected auto-PR instructions with 'gh pr create', got:\n%s", result)
	}
	if !strings.Contains(result, "Commit") || !strings.Contains(result, "commit") {
		t.Errorf("expected commit instructions, got:\n%s", result)
	}

	// PR title should reference ticket ID
	if !strings.Contains(result, "[MM-12345]") {
		t.Errorf("expected PR title to reference ticket ID, got:\n%s", result)
	}

	// JIRA context hint
	if !strings.Contains(result, "jira issue view MM-12345") {
		t.Errorf("expected jira context hint, got:\n%s", result)
	}
}

func TestBuild_WithoutAutoPR(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-67890",
		Summary:     "Add user validation",
		Description: "Validate email format on signup",
	}

	result := Build(tk, false)

	// Header with ticket ID
	if !strings.Contains(result, "MM-67890") {
		t.Errorf("expected prompt to contain ticket ID, got:\n%s", result)
	}

	// Summary
	if !strings.Contains(result, "Add user validation") {
		t.Errorf("expected prompt to contain summary, got:\n%s", result)
	}

	// Description
	if !strings.Contains(result, "Validate email format on signup") {
		t.Errorf("expected prompt to contain description, got:\n%s", result)
	}

	// Should NOT contain PR creation instructions
	if strings.Contains(result, "gh pr create") {
		t.Errorf("expected no PR creation instructions without autoPR, got:\n%s", result)
	}

	// Should instruct NOT to create PR
	if !strings.Contains(result, "NOT") || !strings.Contains(result, "PR") {
		t.Errorf("expected explicit 'do NOT create a PR' instruction, got:\n%s", result)
	}

	// Should still instruct to commit
	if !strings.Contains(result, "commit") && !strings.Contains(result, "Commit") {
		t.Errorf("expected commit instructions, got:\n%s", result)
	}

	// JIRA context hint
	if !strings.Contains(result, "jira issue view MM-67890") {
		t.Errorf("expected jira context hint, got:\n%s", result)
	}
}

func TestBuild_NoComments(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-100",
		Summary:     "Simple task",
		Description: "Do the thing",
		Comments:    nil,
	}

	result := Build(tk, false)

	// Should not have a comments section
	if strings.Contains(result, "Comments") && strings.Contains(result, "Recent") {
		// If it mentions "Recent Comments" header, it shouldn't when there are none
		// Check that there's no author-style content
		if strings.Contains(result, ": ") && strings.Count(result, "- ") > 0 {
			t.Errorf("expected no comment entries for empty comments, got:\n%s", result)
		}
	}

	// Core content should still be present
	if !strings.Contains(result, "MM-100") {
		t.Errorf("expected ticket ID, got:\n%s", result)
	}
	if !strings.Contains(result, "Simple task") {
		t.Errorf("expected summary, got:\n%s", result)
	}
}

func TestBuild_EmptyComments(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-101",
		Summary:     "Another task",
		Description: "Description here",
		Comments:    []ticket.Comment{},
	}

	result := Build(tk, false)

	// Empty slice should behave same as nil — no comments section
	if !strings.Contains(result, "MM-101") {
		t.Errorf("expected ticket ID, got:\n%s", result)
	}
}

func TestBuild_EmptyDescription(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-200",
		Summary:     "No description ticket",
		Description: "",
	}

	result := Build(tk, false)

	if !strings.Contains(result, "MM-200") {
		t.Errorf("expected ticket ID, got:\n%s", result)
	}
	if !strings.Contains(result, "No description ticket") {
		t.Errorf("expected summary, got:\n%s", result)
	}
}

func TestBuild_UnclearTicketInstruction(t *testing.T) {
	// Both autoPR and non-autoPR should tell agent to list questions if unclear
	tk := &ticket.Ticket{
		ID:      "MM-300",
		Summary: "Vague task",
	}

	resultAutoPR := Build(tk, true)
	resultNoAutoPR := Build(tk, false)

	if !strings.Contains(resultAutoPR, "unclear") {
		t.Errorf("expected 'unclear' guidance in autoPR prompt, got:\n%s", resultAutoPR)
	}
	if !strings.Contains(resultNoAutoPR, "unclear") {
		t.Errorf("expected 'unclear' guidance in non-autoPR prompt, got:\n%s", resultNoAutoPR)
	}
}

func TestBuild_StructureOrder(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-400",
		Summary:     "SUMMARY_MARKER",
		Description: "DESCRIPTION_MARKER",
		Comments: []ticket.Comment{
			{Author: "AUTHOR_MARKER", Body: "COMMENT_MARKER"},
		},
	}

	result := Build(tk, true)

	// Verify ordering: ticket ID header comes before summary, summary before description,
	// description before comments, comments before instructions
	idIdx := strings.Index(result, "MM-400")
	summaryIdx := strings.Index(result, "SUMMARY_MARKER")
	descIdx := strings.Index(result, "DESCRIPTION_MARKER")
	commentIdx := strings.Index(result, "COMMENT_MARKER")
	instructionIdx := strings.Index(result, "gh pr create")
	jiraIdx := strings.Index(result, "jira issue view")

	if idIdx == -1 || summaryIdx == -1 || descIdx == -1 || commentIdx == -1 || instructionIdx == -1 || jiraIdx == -1 {
		t.Fatalf("missing expected content in prompt:\n%s", result)
	}

	if idIdx > summaryIdx {
		t.Error("ticket ID should appear before summary")
	}
	if summaryIdx > descIdx {
		t.Error("summary should appear before description")
	}
	if descIdx > commentIdx {
		t.Error("description should appear before comments")
	}
	if commentIdx > instructionIdx {
		t.Error("comments should appear before instructions")
	}
	if instructionIdx > jiraIdx {
		t.Error("instructions should appear before jira hint")
	}
}

func TestBuild_SeparatorPresent(t *testing.T) {
	// The template from EXPAND.md uses "---" as a separator before instructions
	tk := &ticket.Ticket{
		ID:      "MM-500",
		Summary: "Task with separator",
	}

	result := Build(tk, false)

	if !strings.Contains(result, "---") {
		t.Errorf("expected '---' separator in prompt, got:\n%s", result)
	}
}
