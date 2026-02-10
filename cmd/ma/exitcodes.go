package main

const (
	ExitSuccess          = 0 // Ticket processed, PR created (if --auto-pr)
	ExitAgentError       = 1 // Agent failed or timed out
	ExitTicketFetchError = 2 // Could not fetch ticket from JIRA
	ExitWorkspaceError   = 3 // Workspace creation/setup failed
	ExitConfigError      = 4 // Config loading or validation failed
	ExitSandboxError     = 5 // Docker image pull or container start failed
	ExitPartialSuccess   = 6 // Agent completed but PR creation failed
)
