package prompt

import (
	"fmt"
	"strings"

	"github.com/christopher/co/ticket"
)

// Options configures prompt generation.
type Options struct {
	AutoPR            bool
	DraftPR           bool     // use --draft flag on gh pr create
	Repos             []string // Repository names in the workspace
	TicketURL         string   // full JIRA URL for PR body
	PRTemplate        string   // PR body template content
	ContribGuidelines string   // project-specific contribution guidelines section
	PreCommitChecks   []string // commands to run before committing
	MultiRepo         bool     // whether to generate multi-repo PR guidance
}

func Build(t *ticket.Ticket, opts Options) string {
	var b strings.Builder

	writeTaskHeader(&b, t)

	if opts.ContribGuidelines != "" {
		writeContribGuidelines(&b, opts.ContribGuidelines)
	}

	if len(opts.PreCommitChecks) > 0 {
		writePreCommitChecks(&b, opts.PreCommitChecks)
	}

	if len(opts.Repos) > 0 {
		writeWorkspaceLayout(&b, opts.Repos)
	}

	if opts.MultiRepo && len(opts.Repos) > 1 {
		writeMultiRepoGuidance(&b)
	}

	writeInstructions(&b, t, opts)

	return b.String()
}

func writeTaskHeader(b *strings.Builder, t *ticket.Ticket) {
	fmt.Fprintf(b, "## Task: Implement %s\n\n", t.ID)
	fmt.Fprintf(b, "**Summary:** %s\n\n", t.Summary)

	if t.Description != "" {
		fmt.Fprintf(b, "**Description:**\n%s\n\n", t.Description)
	}

	if len(t.Comments) > 0 {
		b.WriteString("**Recent Comments:**\n")
		for _, c := range t.Comments {
			fmt.Fprintf(b, "- %s: %s\n", c.Author, c.Body)
		}
		b.WriteString("\n")
	}
}

func writeContribGuidelines(b *strings.Builder, guidelines string) {
	b.WriteString("## Contribution Guidelines\n\n")
	b.WriteString(guidelines)
	b.WriteString("\n\n")
}

func writePreCommitChecks(b *strings.Builder, checks []string) {
	b.WriteString("## Pre-Commit Checks\n\n")
	b.WriteString("Before committing, run these checks and fix any issues:\n")
	for _, check := range checks {
		fmt.Fprintf(b, "- `%s`\n", check)
	}
	b.WriteString("\nDo not create a PR until all checks pass.\n\n")
}

func writeWorkspaceLayout(b *strings.Builder, repos []string) {
	b.WriteString("**Workspace layout:**\n")
	b.WriteString("Your working directory contains these repositories as subdirectories:\n")
	for _, r := range repos {
		fmt.Fprintf(b, "- `%s/`\n", r)
	}
	b.WriteString("\nMake changes in the appropriate repository subdirectory.\n\n")
}

func writeMultiRepoGuidance(b *strings.Builder) {
	b.WriteString("## Multi-Repo Changes\n\n")
	b.WriteString("This workspace has multiple repositories. If your changes span repos:\n")
	b.WriteString("1. Commit changes in each repo separately\n")
	b.WriteString("2. Create a PR in each repo that has changes\n")
	b.WriteString("3. Reference the related PRs in each PR body (e.g. \"Related: mattermost/enterprise#123\")\n")
	b.WriteString("4. Ensure each PR can build and test independently\n\n")
}

func writeInstructions(b *strings.Builder, t *ticket.Ticket, opts Options) {
	b.WriteString("---\n\n")

	if opts.AutoPR {
		b.WriteString("Implement this ticket. When done, commit your changes:\n")
		b.WriteString("1. Commit all relevant files\n")

		draft := ""
		if opts.DraftPR {
			draft = " --draft"
		}

		if opts.PRTemplate != "" {
			fmt.Fprintf(b, "2. Create a PR with: `gh pr create --title \"[%s] <summary>\"%s`\n", t.ID, draft)
			b.WriteString("   Use the following PR template for the body:\n\n")
			b.WriteString("   ```\n")
			b.WriteString("   " + strings.ReplaceAll(opts.PRTemplate, "\n", "\n   "))
			b.WriteString("\n   ```\n\n")
		} else {
			fmt.Fprintf(b, "2. Create a PR with: `gh pr create --title \"[%s] <summary>\" --body \"<description>\"%s`\n\n", t.ID, draft)
		}

		if opts.TicketURL != "" {
			fmt.Fprintf(b, "   Include this link in the PR body: %s\n\n", opts.TicketURL)
		}
	} else {
		b.WriteString("Implement this ticket. When done, commit your changes.\n")
		b.WriteString("Do NOT create a PR - the developer will review first.\n\n")
	}

	b.WriteString("If the ticket is unclear, list what questions need to be answered before you can proceed.\n")
}
