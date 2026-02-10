package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

// WebhookServer is an HTTP server that receives JIRA webhooks and processes matching tickets.
type WebhookServer struct {
	App          *App
	Port         int
	Parallel     int
	SandboxImage string
	Project      string

	queue   chan string // ticket ID queue
	results sync.Map    // ticketID → *RunResult
}

// JIRAWebhookPayload represents the relevant fields from a JIRA webhook event.
type JIRAWebhookPayload struct {
	WebhookEvent string `json:"webhookEvent"`
	Issue        struct {
		Key    string `json:"key"`
		Fields struct {
			Summary string `json:"summary"`
			Labels  []struct {
				Name string `json:"name"`
			} `json:"labels"`
			Assignee *struct {
				EmailAddress string `json:"emailAddress"`
			} `json:"assignee"`
			Project struct {
				Key string `json:"key"`
			} `json:"project"`
			Status struct {
				Name string `json:"name"`
			} `json:"status"`
		} `json:"fields"`
	} `json:"issue"`
}

func (s *WebhookServer) Run(ctx context.Context) error {
	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	s.queue = make(chan string, 100)

	// Start workers
	var wg sync.WaitGroup
	for i := 0; i < s.Parallel; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			s.worker(ctx, workerID)
		}(i)
	}

	// HTTP server
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", s.handleWebhook)
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/status/", s.handleStatus)

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", s.Port),
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer shutdownCancel()
		srv.Shutdown(shutdownCtx)
	}()

	slog.Info("webhook server starting", "port", s.Port, "workers", s.Parallel)
	err := srv.ListenAndServe()
	if err == http.ErrServerClosed {
		err = nil
	}

	// Drain queue and wait for workers
	close(s.queue)
	wg.Wait()

	return err
}

func (s *WebhookServer) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var payload JIRAWebhookPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	ticketID := payload.Issue.Key
	if ticketID == "" {
		http.Error(w, "missing issue key", http.StatusBadRequest)
		return
	}

	if !s.shouldProcess(payload) {
		slog.Info("webhook ignored", "ticket", ticketID, "event", payload.WebhookEvent)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	select {
	case s.queue <- ticketID:
		slog.Info("ticket queued", "ticket", ticketID)
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]string{
			"status": "queued",
			"ticket": ticketID,
		})
	default:
		slog.Warn("queue full, rejecting", "ticket", ticketID)
		http.Error(w, "queue full", http.StatusServiceUnavailable)
	}
}

func (s *WebhookServer) shouldProcess(p JIRAWebhookPayload) bool {
	triggerLabel := "ma-automate"
	triggerStatus := "Automate"
	if s.App.Config.Webhook.TriggerLabel != "" {
		triggerLabel = s.App.Config.Webhook.TriggerLabel
	}
	if s.App.Config.Webhook.TriggerStatus != "" {
		triggerStatus = s.App.Config.Webhook.TriggerStatus
	}

	// Check allowed prefixes
	if len(s.App.Config.Webhook.AllowedPrefixes) > 0 {
		prefix := strings.SplitN(p.Issue.Key, "-", 2)
		if len(prefix) < 2 {
			return false
		}
		allowed := false
		for _, ap := range s.App.Config.Webhook.AllowedPrefixes {
			if strings.EqualFold(prefix[0], ap) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}

	switch p.WebhookEvent {
	case "jira:issue_created":
		return hasLabel(p, triggerLabel)
	case "jira:issue_updated":
		return p.Issue.Fields.Status.Name == triggerStatus || hasLabel(p, triggerLabel)
	default:
		return false
	}
}

func hasLabel(p JIRAWebhookPayload, label string) bool {
	for _, l := range p.Issue.Fields.Labels {
		if l.Name == label {
			return true
		}
	}
	return false
}

func (s *WebhookServer) worker(ctx context.Context, id int) {
	for ticketID := range s.queue {
		if ctx.Err() != nil {
			return
		}

		slog.Info("processing ticket", "worker", id, "ticket", ticketID)
		result := s.App.runSingleTicket(ctx, ticketID, BatchOptions{
			Headless:     true,
			SandboxImage: s.SandboxImage,
			Project:      s.Project,
		})

		s.results.Store(ticketID, result)

		if result.Success {
			slog.Info("ticket completed", "worker", id, "ticket", ticketID, "prs", result.PRURLs)
		} else {
			slog.Error("ticket failed", "worker", id, "ticket", ticketID, "error", result.Error)
		}

		// Fire completion webhook if configured
		if s.App.Config.NotifyWebhook != "" {
			notifyCompletion(s.App.Config.NotifyWebhook, result, 0)
		}
	}
}

func (s *WebhookServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *WebhookServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	// Extract ticketID from path: /status/<ticketID>
	ticketID := strings.TrimPrefix(r.URL.Path, "/status/")
	if ticketID == "" {
		http.Error(w, "missing ticket ID", http.StatusBadRequest)
		return
	}
	if v, ok := s.results.Load(ticketID); ok {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
		return
	}
	http.Error(w, "not found", http.StatusNotFound)
}
