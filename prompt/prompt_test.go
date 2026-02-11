package prompt

import (
	"strings"
	"testing"

	"github.com/christopher/co/ticket"
)

func TestRender_DefaultTemplate_WithAutoPR(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-12345",
		Summary:     "Fix login bug",
		Description: "Users cannot log in with SSO",
		Comments: []ticket.Comment{
			{Author: "Alice", Body: "I can reproduce this"},
			{Author: "Bob", Body: "Fix should go in auth module"},
		},
	}

	result, err := Render("", Data{
		Ticket: tk,
		AutoPR: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, want := range []string{
		"## Task: Implement MM-12345",
		"Fix login bug",
		"Users cannot log in with SSO",
		"Alice: I can reproduce this",
		"Bob: Fix should go in auth module",
		"gh pr create",
		"[MM-12345]",
		"commit",
	} {
		if !strings.Contains(result, want) {
			t.Errorf("expected prompt to contain %q, got:\n%s", want, result)
		}
	}
}

func TestRender_DefaultTemplate_WithoutAutoPR(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-67890",
		Summary:     "Add user validation",
		Description: "Validate email format on signup",
	}

	result, err := Render("", Data{
		Ticket: tk,
		AutoPR: false,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(result, "gh pr create") {
		t.Errorf("expected no PR creation instructions without AutoPR, got:\n%s", result)
	}
	if !strings.Contains(result, "Do NOT create a PR") {
		t.Errorf("expected 'Do NOT create a PR' instruction, got:\n%s", result)
	}
	if !strings.Contains(result, "commit") {
		t.Errorf("expected commit instructions, got:\n%s", result)
	}
}

func TestRender_DefaultTemplate_NoDescription(t *testing.T) {
	tk := &ticket.Ticket{
		ID:          "MM-200",
		Summary:     "No description ticket",
		Description: "",
	}

	result, err := Render("", Data{Ticket: tk})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(result, "**Description:**") {
		t.Errorf("expected no description section for empty description, got:\n%s", result)
	}
	if !strings.Contains(result, "No description ticket") {
		t.Errorf("expected summary to be present, got:\n%s", result)
	}
}

func TestRender_DefaultTemplate_NoComments(t *testing.T) {
	tk := &ticket.Ticket{
		ID:       "MM-100",
		Summary:  "Simple task",
		Comments: nil,
	}

	result, err := Render("", Data{Ticket: tk})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(result, "Recent Comments") {
		t.Errorf("expected no comments section for nil comments, got:\n%s", result)
	}
	if !strings.Contains(result, "MM-100") {
		t.Errorf("expected ticket ID, got:\n%s", result)
	}
}

func TestRender_DefaultTemplate_WithRepos(t *testing.T) {
	tk := &ticket.Ticket{
		ID:      "MM-300",
		Summary: "Multi-repo task",
	}

	result, err := Render("", Data{
		Ticket: tk,
		Repos:  []string{"mattermost", "enterprise"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(result, "Workspace layout") {
		t.Errorf("expected workspace layout section, got:\n%s", result)
	}
	if !strings.Contains(result, "`mattermost/`") {
		t.Errorf("expected mattermost repo listed, got:\n%s", result)
	}
	if !strings.Contains(result, "`enterprise/`") {
		t.Errorf("expected enterprise repo listed, got:\n%s", result)
	}
	if !strings.Contains(result, "appropriate repository subdirectory") {
		t.Errorf("expected repo guidance, got:\n%s", result)
	}
}

func TestRender_DefaultTemplate_WithTicketURL(t *testing.T) {
	tk := &ticket.Ticket{
		ID:      "MM-100",
		Summary: "test",
	}

	result, err := Render("", Data{
		Ticket:    tk,
		AutoPR:    true,
		TicketURL: "https://mattermost.atlassian.net/browse/MM-100",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(result, "https://mattermost.atlassian.net/browse/MM-100") {
		t.Errorf("expected JIRA link, got:\n%s", result)
	}
	if !strings.Contains(result, "Include this link") {
		t.Errorf("expected link instruction, got:\n%s", result)
	}
}

func TestRender_DefaultTemplate_UnclearTicket(t *testing.T) {
	tk := &ticket.Ticket{
		ID:      "MM-400",
		Summary: "Vague task",
	}

	resultAutoPR, err := Render("", Data{Ticket: tk, AutoPR: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	resultNoAutoPR, err := Render("", Data{Ticket: tk, AutoPR: false})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(resultAutoPR, "unclear") {
		t.Errorf("expected 'unclear' guidance in autoPR prompt, got:\n%s", resultAutoPR)
	}
	if !strings.Contains(resultNoAutoPR, "unclear") {
		t.Errorf("expected 'unclear' guidance in non-autoPR prompt, got:\n%s", resultNoAutoPR)
	}
}

func TestRender_CustomTemplate(t *testing.T) {
	tk := &ticket.Ticket{
		ID:      "PROJ-1",
		Summary: "Custom template test",
	}

	customTmpl := `Ticket: {{ .Ticket.ID }} - {{ .Ticket.Summary }}
AutoPR: {{ .AutoPR }}`

	result, err := Render(customTmpl, Data{
		Ticket: tk,
		AutoPR: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(result, "Ticket: PROJ-1 - Custom template test") {
		t.Errorf("expected custom template output, got:\n%s", result)
	}
	if !strings.Contains(result, "AutoPR: true") {
		t.Errorf("expected AutoPR value in output, got:\n%s", result)
	}
}

func TestRender_EmptyTemplate_UsesDefault(t *testing.T) {
	tk := &ticket.Ticket{
		ID:      "MM-500",
		Summary: "Default template check",
	}

	result, err := Render("", Data{Ticket: tk})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should produce the default template output
	if !strings.Contains(result, "## Task: Implement MM-500") {
		t.Errorf("expected default template header, got:\n%s", result)
	}
	if !strings.Contains(result, "unclear") {
		t.Errorf("expected 'unclear' guidance from default template, got:\n%s", result)
	}
}

func TestRender_InvalidTemplate(t *testing.T) {
	_, err := Render("{{ .Invalid | bad_func }}", Data{
		Ticket: &ticket.Ticket{ID: "X-1", Summary: "test"},
	})
	if err == nil {
		t.Error("expected error for invalid template, got nil")
	}
}
