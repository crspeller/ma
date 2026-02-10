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

	result := Build(tk, Options{AutoPR: true})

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

}

func TestBuild_WithoutAutoPR(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-67890",
		Summary:     "Add user validation",
		Description: "Validate email format on signup",
	}

	result := Build(tk, Options{})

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

}

func TestBuild_NoComments(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-100",
		Summary:     "Simple task",
		Description: "Do the thing",
		Comments:    nil,
	}

	result := Build(tk, Options{})

	// Should not have a comments section
	if strings.Contains(result, "Recent Comments") {
		t.Errorf("expected no comments section for nil comments, got:\n%s", result)
	}

	// Core content should still be present
	if !strings.Contains(result, "MM-100") {
		t.Errorf("expected ticket ID, got:\n%s", result)
	}
	if !strings.Contains(result, "Simple task") {
		t.Errorf("expected summary, got:\n%s", result)
	}
}

func TestBuild_EmptyDescription(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-200",
		Summary:     "No description ticket",
		Description: "",
	}

	result := Build(tk, Options{})

	// Should not have a description section when description is empty
	if strings.Contains(result, "**Description:**") {
		t.Errorf("expected no description section for empty description, got:\n%s", result)
	}
}

func TestBuild_UnclearTicketInstruction(t *testing.T) {
	// Both autoPR and non-autoPR should tell agent to list questions if unclear
	tk := &ticket.Ticket{
		ID:      "MM-300",
		Summary: "Vague task",
	}

	resultAutoPR := Build(tk, Options{AutoPR: true})
	resultNoAutoPR := Build(tk, Options{})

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

	result := Build(tk, Options{AutoPR: true})

	// Verify ordering: ticket ID header comes before summary, summary before description,
	// description before comments, comments before instructions
	idIdx := strings.Index(result, "MM-400")
	summaryIdx := strings.Index(result, "SUMMARY_MARKER")
	descIdx := strings.Index(result, "DESCRIPTION_MARKER")
	commentIdx := strings.Index(result, "COMMENT_MARKER")
	instructionIdx := strings.Index(result, "gh pr create")

	if idIdx == -1 || summaryIdx == -1 || descIdx == -1 || commentIdx == -1 || instructionIdx == -1 {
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
}

// --- Phase 3 new tests ---

func TestBuild_WithContribGuidelines(t *testing.T) {
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{
		ContribGuidelines: "Follow the style guide",
	})
	if !strings.Contains(result, "Contribution Guidelines") {
		t.Errorf("expected Contribution Guidelines section, got:\n%s", result)
	}
	if !strings.Contains(result, "Follow the style guide") {
		t.Errorf("expected guidelines content, got:\n%s", result)
	}
}

func TestBuild_WithPreCommitChecks(t *testing.T) {
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{
		PreCommitChecks: []string{"make check-style", "make test"},
	})
	if !strings.Contains(result, "Pre-Commit Checks") {
		t.Errorf("expected Pre-Commit Checks section, got:\n%s", result)
	}
	if !strings.Contains(result, "`make check-style`") {
		t.Errorf("expected check-style command, got:\n%s", result)
	}
	if !strings.Contains(result, "`make test`") {
		t.Errorf("expected test command, got:\n%s", result)
	}
}

func TestBuild_WithPRTemplate(t *testing.T) {
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{
		AutoPR:     true,
		PRTemplate: "## Summary\n\n## Test Plan\n",
	})
	if !strings.Contains(result, "## Summary") {
		t.Errorf("expected PR template Summary section, got:\n%s", result)
	}
	if !strings.Contains(result, "## Test Plan") {
		t.Errorf("expected PR template Test Plan section, got:\n%s", result)
	}
	if !strings.Contains(result, "PR template for the body") {
		t.Errorf("expected PR template instruction, got:\n%s", result)
	}
}

func TestBuild_DraftPR(t *testing.T) {
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{AutoPR: true, DraftPR: true})
	if !strings.Contains(result, "--draft") {
		t.Errorf("expected --draft flag, got:\n%s", result)
	}
}

func TestBuild_NoDraftPRByDefault(t *testing.T) {
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{AutoPR: true})
	if strings.Contains(result, "--draft") {
		t.Errorf("expected no --draft flag by default, got:\n%s", result)
	}
}

func TestBuild_JIRALink(t *testing.T) {
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{
		AutoPR:    true,
		TicketURL: "https://mattermost.atlassian.net/browse/MM-100",
	})
	if !strings.Contains(result, "https://mattermost.atlassian.net/browse/MM-100") {
		t.Errorf("expected JIRA link, got:\n%s", result)
	}
}

func TestBuild_MultiRepoGuidance(t *testing.T) {
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{
		MultiRepo: true,
		Repos:     []string{"mattermost", "enterprise"},
	})
	if !strings.Contains(result, "Multi-Repo") {
		t.Errorf("expected Multi-Repo guidance, got:\n%s", result)
	}
}

func TestBuild_MultiRepoSingleRepo(t *testing.T) {
	// MultiRepo=true but only 1 repo should NOT show multi-repo guidance
	tk := &ticket.Ticket{ID: "MM-100", Summary: "test"}
	result := Build(tk, Options{
		MultiRepo: true,
		Repos:     []string{"mattermost"},
	})
	if strings.Contains(result, "Multi-Repo") {
		t.Errorf("expected no Multi-Repo guidance with single repo, got:\n%s", result)
	}
}

func TestBuild_StructureOrderWithNewSections(t *testing.T) {
	tk := &ticket.Ticket{
		ID:      "MM-500",
		Summary: "SUMMARY_MARKER",
	}

	result := Build(tk, Options{
		AutoPR:            true,
		ContribGuidelines: "GUIDELINES_MARKER",
		PreCommitChecks:   []string{"CHECK_MARKER"},
		Repos:             []string{"mattermost", "enterprise"},
		MultiRepo:         true,
	})

	guidelinesIdx := strings.Index(result, "GUIDELINES_MARKER")
	checksIdx := strings.Index(result, "CHECK_MARKER")
	reposIdx := strings.Index(result, "Workspace layout")
	multiIdx := strings.Index(result, "Multi-Repo")
	instructionIdx := strings.Index(result, "gh pr create")

	if guidelinesIdx == -1 || checksIdx == -1 || reposIdx == -1 || multiIdx == -1 || instructionIdx == -1 {
		t.Fatalf("missing expected content in prompt:\n%s", result)
	}

	if guidelinesIdx > checksIdx {
		t.Error("guidelines should appear before checks")
	}
	if checksIdx > reposIdx {
		t.Error("checks should appear before repos")
	}
	if reposIdx > multiIdx {
		t.Error("repos should appear before multi-repo guidance")
	}
	if multiIdx > instructionIdx {
		t.Error("multi-repo guidance should appear before instructions")
	}
}
