package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/christopher/co/config"
)

func TestWebhookHandler_ValidPayload(t *testing.T) {
	srv := &WebhookServer{
		App:   &App{Config: &config.Config{}},
		queue: make(chan string, 10),
	}

	payload := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"key": "MM-100",
			"fields": {
				"summary": "Test",
				"labels": [{"name": "ma-automate"}],
				"project": {"key": "MM"}
			}
		}
	}`

	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload))
	w := httptest.NewRecorder()

	srv.handleWebhook(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("expected %d, got %d", http.StatusAccepted, w.Code)
	}

	select {
	case ticketID := <-srv.queue:
		if ticketID != "MM-100" {
			t.Errorf("expected MM-100, got %q", ticketID)
		}
	default:
		t.Error("expected ticket in queue")
	}
}

func TestWebhookHandler_NoLabel(t *testing.T) {
	srv := &WebhookServer{
		App:   &App{Config: &config.Config{}},
		queue: make(chan string, 10),
	}

	payload := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"key": "MM-100",
			"fields": {
				"summary": "Test",
				"labels": [],
				"project": {"key": "MM"}
			}
		}
	}`

	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload))
	w := httptest.NewRecorder()

	srv.handleWebhook(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("expected %d, got %d", http.StatusNoContent, w.Code)
	}
	if len(srv.queue) != 0 {
		t.Error("expected empty queue")
	}
}

func TestWebhookHandler_InvalidJSON(t *testing.T) {
	srv := &WebhookServer{
		App:   &App{Config: &config.Config{}},
		queue: make(chan string, 10),
	}

	req := httptest.NewRequest("POST", "/webhook", strings.NewReader("not json"))
	w := httptest.NewRecorder()

	srv.handleWebhook(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestWebhookHandler_QueueFull(t *testing.T) {
	srv := &WebhookServer{
		App:   &App{Config: &config.Config{}},
		queue: make(chan string), // zero capacity
	}

	payload := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"key": "MM-100",
			"fields": {
				"summary": "Test",
				"labels": [{"name": "ma-automate"}]
			}
		}
	}`

	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload))
	w := httptest.NewRecorder()

	srv.handleWebhook(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("expected %d, got %d", http.StatusServiceUnavailable, w.Code)
	}
}

func TestWebhookHandler_MissingIssueKey(t *testing.T) {
	srv := &WebhookServer{
		App:   &App{Config: &config.Config{}},
		queue: make(chan string, 10),
	}

	payload := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"fields": {"summary": "Test"}
		}
	}`

	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload))
	w := httptest.NewRecorder()

	srv.handleWebhook(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestWebhookHandler_MethodNotAllowed(t *testing.T) {
	srv := &WebhookServer{
		App:   &App{Config: &config.Config{}},
		queue: make(chan string, 10),
	}

	req := httptest.NewRequest("GET", "/webhook", nil)
	w := httptest.NewRecorder()

	srv.handleWebhook(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected %d, got %d", http.StatusMethodNotAllowed, w.Code)
	}
}

func TestWebhookHandler_UpdateWithTriggerStatus(t *testing.T) {
	srv := &WebhookServer{
		App:   &App{Config: &config.Config{}},
		queue: make(chan string, 10),
	}

	payload := `{
		"webhookEvent": "jira:issue_updated",
		"issue": {
			"key": "MM-200",
			"fields": {
				"summary": "Test",
				"labels": [],
				"status": {"name": "Automate"}
			}
		}
	}`

	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload))
	w := httptest.NewRecorder()

	srv.handleWebhook(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("expected %d, got %d", http.StatusAccepted, w.Code)
	}
}

func TestWebhookHandler_CustomTriggerLabel(t *testing.T) {
	srv := &WebhookServer{
		App: &App{Config: &config.Config{
			Webhook: config.WebhookConfig{TriggerLabel: "auto-agent"},
		}},
		queue: make(chan string, 10),
	}

	// Default label should not match
	payload := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"key": "MM-300",
			"fields": {
				"summary": "Test",
				"labels": [{"name": "ma-automate"}]
			}
		}
	}`
	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload))
	w := httptest.NewRecorder()
	srv.handleWebhook(w, req)
	if w.Code != http.StatusNoContent {
		t.Errorf("expected %d with wrong label, got %d", http.StatusNoContent, w.Code)
	}

	// Custom label should match
	payload2 := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"key": "MM-300",
			"fields": {
				"summary": "Test",
				"labels": [{"name": "auto-agent"}]
			}
		}
	}`
	req2 := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload2))
	w2 := httptest.NewRecorder()
	srv.handleWebhook(w2, req2)
	if w2.Code != http.StatusAccepted {
		t.Errorf("expected %d with custom label, got %d", http.StatusAccepted, w2.Code)
	}
}

func TestWebhookHandler_AllowedPrefixes(t *testing.T) {
	srv := &WebhookServer{
		App: &App{Config: &config.Config{
			Webhook: config.WebhookConfig{AllowedPrefixes: []string{"PLG"}},
		}},
		queue: make(chan string, 10),
	}

	// MM prefix should be rejected
	payload := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"key": "MM-100",
			"fields": {
				"summary": "Test",
				"labels": [{"name": "ma-automate"}]
			}
		}
	}`
	req := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload))
	w := httptest.NewRecorder()
	srv.handleWebhook(w, req)
	if w.Code != http.StatusNoContent {
		t.Errorf("expected %d for disallowed prefix, got %d", http.StatusNoContent, w.Code)
	}

	// PLG prefix should be accepted
	payload2 := `{
		"webhookEvent": "jira:issue_created",
		"issue": {
			"key": "PLG-100",
			"fields": {
				"summary": "Test",
				"labels": [{"name": "ma-automate"}]
			}
		}
	}`
	req2 := httptest.NewRequest("POST", "/webhook", strings.NewReader(payload2))
	w2 := httptest.NewRecorder()
	srv.handleWebhook(w2, req2)
	if w2.Code != http.StatusAccepted {
		t.Errorf("expected %d for allowed prefix, got %d", http.StatusAccepted, w2.Code)
	}
}

func TestHealthEndpoint(t *testing.T) {
	srv := &WebhookServer{App: &App{Config: &config.Config{}}}

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	srv.handleHealth(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected %d, got %d", http.StatusOK, w.Code)
	}

	var resp map[string]string
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["status"] != "ok" {
		t.Errorf("expected status 'ok', got %q", resp["status"])
	}
}

func TestStatusEndpoint_NotFound(t *testing.T) {
	srv := &WebhookServer{App: &App{Config: &config.Config{}}}

	req := httptest.NewRequest("GET", "/status/MM-999", nil)
	w := httptest.NewRecorder()

	srv.handleStatus(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestStatusEndpoint_Found(t *testing.T) {
	srv := &WebhookServer{App: &App{Config: &config.Config{}}}
	srv.results.Store("MM-100", &RunResult{
		TicketID: "MM-100",
		Success:  true,
		PRURLs:   []string{"https://github.com/org/repo/pull/1"},
	})

	req := httptest.NewRequest("GET", "/status/MM-100", nil)
	w := httptest.NewRecorder()

	srv.handleStatus(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected %d, got %d", http.StatusOK, w.Code)
	}

	var result RunResult
	json.NewDecoder(w.Body).Decode(&result)
	if result.TicketID != "MM-100" {
		t.Errorf("expected ticket_id 'MM-100', got %q", result.TicketID)
	}
	if !result.Success {
		t.Error("expected success=true")
	}
}

func TestShouldProcess_UnknownEvent(t *testing.T) {
	srv := &WebhookServer{App: &App{Config: &config.Config{}}}
	p := JIRAWebhookPayload{WebhookEvent: "jira:issue_deleted"}
	p.Issue.Key = "MM-100"
	if srv.shouldProcess(p) {
		t.Error("expected unknown event to be rejected")
	}
}
