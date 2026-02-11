package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"github.com/christopher/co/exitcode"
	"github.com/spf13/cobra"
)

// BatchOptions configures a batch run across multiple tickets.
type BatchOptions struct {
	TicketIDs    []string
	Parallel     int
	Headless     bool
	DryRun       bool
	SandboxImage string
	Project      string
}

// BatchResult is the summary of a batch run.
type BatchResult struct {
	Total     int          `json:"total"`
	Succeeded int          `json:"succeeded"`
	Failed    int          `json:"failed"`
	Results   []*RunResult `json:"results"`
}

func (r *BatchResult) JSON() string {
	data, _ := json.MarshalIndent(r, "", "  ")
	return string(data)
}

func newBatchCmd(app *App) *cobra.Command {
	var (
		parallel     int
		headless     bool
		dryRun       bool
		sandboxImage string
		project      string
	)

	cmd := &cobra.Command{
		Use:           "batch <ticket-1> [ticket-2] ...",
		Short:         "Process multiple tickets in parallel",
		GroupID:       "infra",
		Args:          cobra.MinimumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.RunBatch(cmd.Context(), BatchOptions{
				TicketIDs:    args,
				Parallel:     parallel,
				Headless:     headless,
				DryRun:       dryRun,
				SandboxImage: sandboxImage,
				Project:      project,
			})
		},
	}

	cmd.Flags().IntVar(&parallel, "parallel", 1, "max concurrent tickets")
	cmd.Flags().BoolVar(&headless, "headless", false, "CI/CD mode")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be done for each ticket")
	cmd.Flags().StringVar(&sandboxImage, "sandbox-image", "", "override sandbox image")
	cmd.Flags().StringVar(&project, "project", "", "project name")

	return cmd
}

// RunBatch processes multiple tickets concurrently.
func (a *App) RunBatch(ctx context.Context, opts BatchOptions) error {
	if opts.Parallel < 1 {
		opts.Parallel = 1
	}

	results := make([]*RunResult, len(opts.TicketIDs))
	sem := make(chan struct{}, opts.Parallel)
	var wg sync.WaitGroup

	for i, ticketID := range opts.TicketIDs {
		wg.Add(1)
		go func(idx int, tid string) {
			defer wg.Done()
			sem <- struct{}{}        // acquire
			defer func() { <-sem }() // release

			slog.Info("batch: processing ticket", "ticket", tid, "index", idx)
			result := a.runSingleTicket(ctx, tid, opts)
			results[idx] = result
		}(i, ticketID)
	}
	wg.Wait()

	// Build summary
	batch := &BatchResult{
		Total:   len(opts.TicketIDs),
		Results: results,
	}
	for _, r := range results {
		if r.Success {
			batch.Succeeded++
		} else {
			batch.Failed++
		}
	}

	// Output
	if opts.Headless {
		fmt.Fprintln(os.Stdout, batch.JSON())
	} else {
		a.printBatchSummary(batch)
	}

	if batch.Failed > 0 {
		return exitcode.Wrap(exitcode.PartialSuccess, fmt.Errorf("%d/%d tickets failed", batch.Failed, batch.Total))
	}
	return nil
}

// runSingleTicket processes a single ticket for batch/webhook use.
func (a *App) runSingleTicket(ctx context.Context, ticketID string, batchOpts BatchOptions) *RunResult {
	ticketApp := &App{
		Config:    a.Config,
		Fetcher:   a.Fetcher,
		Runner:    a.Runner,
		Workspace: a.Workspace, // shared workspace manager (nil in production until resolved)
	}

	// Dry run — just fetch the ticket, don't create workspace or run agent
	if batchOpts.DryRun {
		tk, err := ticketApp.Fetcher.Fetch(ctx, ticketID)
		if err != nil {
			return &RunResult{TicketID: ticketID, Error: fmt.Sprintf("fetch ticket: %v", err)}
		}
		return &RunResult{TicketID: ticketID, BranchName: buildBranchName(tk.ID, tk.Summary), Success: true}
	}

	if ticketApp.Workspace == nil {
		if err := resolveWorkspace(ctx, ticketApp, batchOpts.Project, ticketID); err != nil {
			return &RunResult{
				TicketID: ticketID,
				Error:    fmt.Sprintf("resolve workspace: %v", err),
			}
		}
	}

	opts := RunTicketOptions{
		TicketID:     ticketID,
		Project:      batchOpts.Project,
		AutoPR:       true,
		Headless:     batchOpts.Headless,
		OutputJSON:   true,
		SandboxImage: batchOpts.SandboxImage,
	}

	result, err := ticketApp.RunTicketWithResult(ctx, opts)
	if err != nil {
		if result != nil {
			result.Error = err.Error()
			return result
		}
		return &RunResult{
			TicketID: ticketID,
			Error:    err.Error(),
		}
	}
	return result
}

func (a *App) printBatchSummary(batch *BatchResult) {
	fmt.Fprintf(os.Stderr, "\n=== Batch Summary ===\n")
	fmt.Fprintf(os.Stderr, "Total: %d  Succeeded: %d  Failed: %d\n\n",
		batch.Total, batch.Succeeded, batch.Failed)

	for _, r := range batch.Results {
		status := "OK"
		if !r.Success {
			status = "FAIL"
		}
		fmt.Fprintf(os.Stderr, "  [%s] %s", status, r.TicketID)
		if len(r.PRURLs) > 0 {
			fmt.Fprintf(os.Stderr, " → %s", r.PRURLs[0])
		}
		if r.Error != "" {
			fmt.Fprintf(os.Stderr, " (%s)", r.Error)
		}
		fmt.Fprintln(os.Stderr)
	}
}
