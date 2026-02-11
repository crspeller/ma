package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/christopher/co/config"
	"github.com/christopher/co/exitcode"
	"github.com/christopher/co/ticket"
)

func TestRunBatch_Sequential(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	fetcher.tickets["PROJ-1"] = &ticket.Ticket{ID: "PROJ-1", Summary: "First"}
	fetcher.tickets["PROJ-2"] = &ticket.Ticket{ID: "PROJ-2", Summary: "Second"}

	err := app.RunBatch(context.Background(), BatchOptions{
		TicketIDs: []string{"PROJ-1", "PROJ-2"},
		Parallel:  1,
		Headless:  true,
	})
	if err != nil {
		t.Fatalf("RunBatch failed: %v", err)
	}

	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.runCalls) != 2 {
		t.Errorf("expected 2 run calls, got %d", len(runner.runCalls))
	}
}

func TestRunBatch_Parallel(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	for i := 1; i <= 5; i++ {
		id := ticketIDForTest("PROJ", i)
		fetcher.tickets[id] = &ticket.Ticket{ID: id, Summary: "Task"}
	}

	err := app.RunBatch(context.Background(), BatchOptions{
		TicketIDs: []string{"PROJ-1", "PROJ-2", "PROJ-3", "PROJ-4", "PROJ-5"},
		Parallel:  3,
		Headless:  true,
	})
	if err != nil {
		t.Fatalf("RunBatch failed: %v", err)
	}

	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.runCalls) != 5 {
		t.Errorf("expected 5 run calls, got %d", len(runner.runCalls))
	}
}

func TestRunBatch_PartialFailure(t *testing.T) {
	app, fetcher, runner, _ := newTestApp()
	fetcher.tickets["PROJ-1"] = &ticket.Ticket{ID: "PROJ-1", Summary: "OK"}
	// PROJ-2 not in fetcher → fetch error

	err := app.RunBatch(context.Background(), BatchOptions{
		TicketIDs: []string{"PROJ-1", "PROJ-2"},
		Parallel:  2,
		Headless:  true,
	})

	if err == nil {
		t.Fatal("expected partial failure error")
	}

	// Check exit code
	code := exitcode.CodeFor(err)
	if code != exitcode.PartialSuccess {
		t.Errorf("expected PartialSuccess (%d), got %d", exitcode.PartialSuccess, code)
	}

	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.runCalls) != 1 {
		t.Errorf("expected 1 run call (only PROJ-1), got %d", len(runner.runCalls))
	}
}

func TestRunBatch_AllFail(t *testing.T) {
	app, _, _, _ := newTestApp()
	// No tickets in fetcher → all fail

	err := app.RunBatch(context.Background(), BatchOptions{
		TicketIDs: []string{"PROJ-1", "PROJ-2"},
		Parallel:  2,
		Headless:  true,
	})

	if err == nil {
		t.Fatal("expected error when all tickets fail")
	}
}

func TestRunBatch_DefaultParallel(t *testing.T) {
	app, fetcher, _, _ := newTestApp()
	fetcher.tickets["PROJ-1"] = &ticket.Ticket{ID: "PROJ-1", Summary: "Task"}

	err := app.RunBatch(context.Background(), BatchOptions{
		TicketIDs: []string{"PROJ-1"},
		Parallel:  0, // should default to 1
		Headless:  true,
	})
	if err != nil {
		t.Fatalf("RunBatch failed: %v", err)
	}
}

func TestBatchResult_JSON(t *testing.T) {
	br := &BatchResult{
		Total:     2,
		Succeeded: 1,
		Failed:    1,
		Results: []*RunResult{
			{TicketID: "MM-1", Success: true},
			{TicketID: "MM-2", Error: "failed"},
		},
	}

	j := br.JSON()
	var parsed BatchResult
	if err := json.Unmarshal([]byte(j), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if parsed.Total != 2 {
		t.Errorf("expected total 2, got %d", parsed.Total)
	}
	if parsed.Succeeded != 1 {
		t.Errorf("expected succeeded 1, got %d", parsed.Succeeded)
	}
}

func TestRunBatch_AgentError(t *testing.T) {
	runner := newMockRunner()
	runner.runErr = errors.New("agent crashed")
	fetcher := newMockFetcher()
	fetcher.tickets["PROJ-1"] = &ticket.Ticket{ID: "PROJ-1", Summary: "Crashy"}
	wsMgr := newMockWorkspaceManager()

	app := &App{
		Config:    &config.Config{Agent: "claude-code"},
		Fetcher:   fetcher,
		Runner:    runner,
		Workspace: wsMgr,
	}

	err := app.RunBatch(context.Background(), BatchOptions{
		TicketIDs: []string{"PROJ-1"},
		Parallel:  1,
		Headless:  true,
	})

	if err == nil {
		t.Fatal("expected error when agent fails")
	}
}

func ticketIDForTest(prefix string, n int) string {
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteString("-")
	b.WriteString(itoa(n))
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
