package prompt

import (
	"fmt"
	"strings"

	"github.com/christopher/co/ticket"
)

// Options configures prompt generation.
type Options struct {
	AutoPR bool
	Repos  []string // Repository names in the workspace
}

func Build(t *ticket.Ticket, opts Options) string {
	var b strings.Builder

	fmt.Fprintf(&b, "## Task: Implement %s\n\n", t.ID)
	fmt.Fprintf(&b, "**Summary:** %s\n\n", t.Summary)

	if t.Description != "" {
		fmt.Fprintf(&b, "**Description:**\n%s\n\n", t.Description)
	}

	if len(t.Comments) > 0 {
		b.WriteString("**Recent Comments:**\n")
		for _, c := range t.Comments {
			fmt.Fprintf(&b, "- %s: %s\n", c.Author, c.Body)
		}
		b.WriteString("\n")
	}

	if len(opts.Repos) > 0 {
		b.WriteString("**Workspace layout:**\n")
		b.WriteString("Your working directory contains these repositories as subdirectories:\n")
		for _, r := range opts.Repos {
			fmt.Fprintf(&b, "- `%s/`\n", r)
		}
		b.WriteString("\nMake changes in the appropriate repository subdirectory.\n\n")
	}

	b.WriteString("---\n\n")

	if opts.AutoPR {
		fmt.Fprintf(&b, "Implement this ticket. When done, commit your changes:\n")
		fmt.Fprintf(&b, "1. Commit all relevant files\n")
		fmt.Fprintf(&b, "2. Create a PR with: gh pr create --title \"[%s] <summary>\" --body \"<description>\"\n\n", t.ID)
		b.WriteString("If the ticket is unclear, list what questions need to be answered before you can proceed.\n")
	} else {
		b.WriteString("Implement this ticket. When done, commit your changes.\n")
		b.WriteString("Do NOT create a PR - the developer will review first.\n\n")
		b.WriteString("If the ticket is unclear, list what questions need to be answered before you can proceed.\n")
	}

	return b.String()
}
