package prompt

import (
	"fmt"
	"strings"

	"github.com/christopher/co/ticket"
)

func Build(t *ticket.Ticket, autoPR bool) string {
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

	b.WriteString("---\n\n")

	if autoPR {
		fmt.Fprintf(&b, "Implement this ticket. When done, commit your changes:\n")
		fmt.Fprintf(&b, "1. Commit all relevant files\n")
		fmt.Fprintf(&b, "2. Create a PR with: gh pr create --title \"[%s] <summary>\" --body \"<description>\"\n\n", t.ID)
		b.WriteString("If the ticket is unclear, list what questions need to be answered before you can proceed.\n")
	} else {
		b.WriteString("Implement this ticket. When done, commit your changes.\n")
		b.WriteString("Do NOT create a PR - the developer will review first.\n\n")
		b.WriteString("If the ticket is unclear, list what questions need to be answered before you can proceed.\n")
	}

	fmt.Fprintf(&b, "\nYou can use `jira issue view %s` for more context.\n", t.ID)

	return b.String()
}
