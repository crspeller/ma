package prompt

import (
	"strings"
	"text/template"

	"github.com/christopher/co/ticket"
)

// Data holds the runtime values passed into a prompt template.
type Data struct {
	Ticket    *ticket.Ticket // ID, Summary, Description, Comments
	AutoPR    bool
	Repos     []string // workspace repo directory names
	TicketURL string   // full JIRA browse URL
}

// DefaultTemplate is used when a project template does not supply its own prompt.md.tmpl.
const DefaultTemplate = `## Task: Implement {{ .Ticket.ID }}

**Summary:** {{ .Ticket.Summary }}
{{- if .Ticket.Description }}

**Description:**
{{ .Ticket.Description }}
{{- end }}
{{- if .Ticket.Comments }}

**Recent Comments:**
{{- range .Ticket.Comments }}
- {{ .Author }}: {{ .Body }}
{{- end }}
{{- end }}
{{- if .Repos }}

**Workspace layout:**
Your working directory contains these repositories as subdirectories:
{{- range .Repos }}
- ` + "`{{ . }}/`" + `
{{- end }}

Make changes in the appropriate repository subdirectory.
{{- end }}

---
{{- if .AutoPR }}

Implement this ticket. When done, commit your changes:
1. Commit all relevant files
2. Create a PR with: ` + "`" + `gh pr create --title "[{{ .Ticket.ID }}] <summary>" --body "<description>"` + "`" + `
{{- if .TicketURL }}

Include this link in the PR body: {{ .TicketURL }}
{{- end }}
{{- else }}

Implement this ticket. When done, commit your changes.
Do NOT create a PR - the developer will review first.
{{- end }}

If the ticket is unclear, list what questions need to be answered before you can proceed.
`

// Render executes a Go text/template with the given data.
// If tmpl is empty, DefaultTemplate is used.
func Render(tmpl string, data Data) (string, error) {
	if tmpl == "" {
		tmpl = DefaultTemplate
	}
	t, err := template.New("prompt").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
