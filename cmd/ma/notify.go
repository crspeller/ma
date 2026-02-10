package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// NotifyPayload is the JSON sent to the completion webhook.
type NotifyPayload struct {
	TicketID  string   `json:"ticket_id"`
	Success   bool     `json:"success"`
	PRURLs    []string `json:"pr_urls,omitempty"`
	Error     string   `json:"error,omitempty"`
	Duration  float64  `json:"duration_seconds"`
	Timestamp string   `json:"timestamp"`
}

func notifyCompletion(webhookURL string, result *RunResult, duration time.Duration) {
	if webhookURL == "" {
		return
	}

	payload := NotifyPayload{
		TicketID:  result.TicketID,
		Success:   result.Success,
		PRURLs:    result.PRURLs,
		Error:     result.Error,
		Duration:  duration.Seconds(),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	data, _ := json.Marshal(payload)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(webhookURL, "application/json", bytes.NewReader(data))
	if err != nil {
		slog.Warn("failed to send completion notification", "error", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		slog.Warn("completion notification returned error", "status", resp.StatusCode)
	}
}

// formatMattermostMessage builds a Mattermost-compatible message for a run result.
func formatMattermostMessage(result *RunResult) string {
	if result.Success && len(result.PRURLs) > 0 {
		return fmt.Sprintf(":white_check_mark: **%s** completed — %s", result.TicketID, result.PRURLs[0])
	}
	if result.Success {
		return fmt.Sprintf(":white_check_mark: **%s** completed (no PR)", result.TicketID)
	}
	return fmt.Sprintf(":x: **%s** failed: %s", result.TicketID, result.Error)
}
