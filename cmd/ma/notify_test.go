package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNotifyCompletion(t *testing.T) {
	var received NotifyPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected application/json, got %s", r.Header.Get("Content-Type"))
		}
		json.NewDecoder(r.Body).Decode(&received)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	result := &RunResult{
		TicketID: "MM-100",
		Success:  true,
		PRURLs:   []string{"https://github.com/org/repo/pull/1"},
	}

	notifyCompletion(srv.URL, result, 30*time.Second)

	if received.TicketID != "MM-100" {
		t.Errorf("expected ticket_id 'MM-100', got %q", received.TicketID)
	}
	if !received.Success {
		t.Error("expected success=true")
	}
	if received.Duration < 29.9 || received.Duration > 30.1 {
		t.Errorf("expected duration ~30s, got %f", received.Duration)
	}
	if received.Timestamp == "" {
		t.Error("expected non-empty timestamp")
	}
}

func TestNotifyCompletion_EmptyURL(t *testing.T) {
	// Should not panic or make any requests
	result := &RunResult{TicketID: "MM-200", Success: true}
	notifyCompletion("", result, time.Second)
}

func TestNotifyCompletion_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()

	// Should not panic; warning is logged
	result := &RunResult{TicketID: "MM-300", Success: false, Error: "agent crashed"}
	notifyCompletion(srv.URL, result, time.Second)
}

func TestFormatMattermostMessage_Success(t *testing.T) {
	result := &RunResult{
		TicketID: "MM-100",
		Success:  true,
		PRURLs:   []string{"https://github.com/org/repo/pull/1"},
	}
	msg := formatMattermostMessage(result)
	if msg == "" {
		t.Error("expected non-empty message")
	}
	if !contains(msg, "MM-100") || !contains(msg, "completed") || !contains(msg, "pull/1") {
		t.Errorf("unexpected message: %q", msg)
	}
}

func TestFormatMattermostMessage_NoPR(t *testing.T) {
	result := &RunResult{
		TicketID: "MM-200",
		Success:  true,
	}
	msg := formatMattermostMessage(result)
	if !contains(msg, "no PR") {
		t.Errorf("expected 'no PR' message, got: %q", msg)
	}
}

func TestFormatMattermostMessage_Failure(t *testing.T) {
	result := &RunResult{
		TicketID: "MM-300",
		Error:    "agent crashed",
	}
	msg := formatMattermostMessage(result)
	if !contains(msg, "failed") || !contains(msg, "agent crashed") {
		t.Errorf("expected failure message, got: %q", msg)
	}
}

func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && len(s) >= len(substr) &&
		(s == substr || containsSubstring(s, substr))
}

func containsSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
