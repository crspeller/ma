package ticket

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// jiraIssueResponse builds a realistic JIRA API v3 issue JSON response.
func jiraIssueResponse(key, summary, descriptionText string, comments []struct{ author, body string }) string {
	// Build ADF description
	var descNode string
	if descriptionText != "" {
		descNode = `{
			"type": "doc",
			"version": 1,
			"content": [
				{
					"type": "paragraph",
					"content": [
						{"type": "text", "text": "` + descriptionText + `"}
					]
				}
			]
		}`
	} else {
		descNode = "null"
	}

	// Build comments array
	var commentNodes []string
	for _, c := range comments {
		commentNodes = append(commentNodes, `{
			"author": {"displayName": "`+c.author+`"},
			"body": {
				"type": "doc",
				"version": 1,
				"content": [
					{
						"type": "paragraph",
						"content": [
							{"type": "text", "text": "`+c.body+`"}
						]
					}
				]
			}
		}`)
	}

	commentsJSON := "[" + strings.Join(commentNodes, ",") + "]"

	return `{
		"key": "` + key + `",
		"fields": {
			"summary": "` + summary + `",
			"description": ` + descNode + `,
			"comment": {
				"comments": ` + commentsJSON + `
			}
		}
	}`
}

func TestJIRAFetcher_Fetch_Success(t *testing.T) {
	comments := []struct{ author, body string }{
		{"Alice", "I can reproduce this bug"},
		{"Bob", "Fix should go in auth module"},
	}
	responseBody := jiraIssueResponse("MM-12345", "Fix login bug", "Users cannot log in with SSO", comments)

	var receivedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")

		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/rest/api/3/issue/MM-12345") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(responseBody))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "secret-token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	ticket, err := fetcher.Fetch(ctx, "MM-12345")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	if ticket.ID != "MM-12345" {
		t.Errorf("expected ID 'MM-12345', got %q", ticket.ID)
	}
	if ticket.Summary != "Fix login bug" {
		t.Errorf("expected summary 'Fix login bug', got %q", ticket.Summary)
	}
	if !strings.Contains(ticket.Description, "Users cannot log in with SSO") {
		t.Errorf("expected description to contain 'Users cannot log in with SSO', got %q", ticket.Description)
	}
	if len(ticket.Comments) != 2 {
		t.Fatalf("expected 2 comments, got %d", len(ticket.Comments))
	}
	if ticket.Comments[0].Author != "Alice" {
		t.Errorf("expected first comment author 'Alice', got %q", ticket.Comments[0].Author)
	}
	if !strings.Contains(ticket.Comments[0].Body, "I can reproduce this bug") {
		t.Errorf("expected first comment body to contain 'I can reproduce this bug', got %q", ticket.Comments[0].Body)
	}
	if ticket.Comments[1].Author != "Bob" {
		t.Errorf("expected second comment author 'Bob', got %q", ticket.Comments[1].Author)
	}

	// Verify Basic auth header
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("dev@example.com:secret-token"))
	if receivedAuth != expectedAuth {
		t.Errorf("expected auth header %q, got %q", expectedAuth, receivedAuth)
	}
}

func TestJIRAFetcher_Fetch_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"errorMessages":["Issue does not exist"]}`))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	_, err := fetcher.Fetch(ctx, "MM-99999")
	if err == nil {
		t.Fatal("expected error for 404 response")
	}
}

func TestJIRAFetcher_Fetch_Unauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"message":"Client must be authenticated"}`))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "bad-token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	_, err := fetcher.Fetch(ctx, "MM-12345")
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
}

func TestJIRAFetcher_Fetch_NetworkError(t *testing.T) {
	fetcher := &JIRAFetcher{
		BaseURL:  "http://localhost:1", // invalid port, won't connect
		Email:    "dev@example.com",
		APIToken: "token",
	}

	ctx := context.Background()
	_, err := fetcher.Fetch(ctx, "MM-12345")
	if err == nil {
		t.Fatal("expected error for network failure")
	}
}

func TestJIRAFetcher_PostComment_Success(t *testing.T) {
	var receivedBody []byte
	var receivedAuth string
	var receivedMethod string
	var receivedPath string
	var receivedContentType string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		receivedMethod = r.Method
		receivedPath = r.URL.Path
		receivedContentType = r.Header.Get("Content-Type")

		var err error
		receivedBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}

		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"id":"10001"}`))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "secret-token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	err := fetcher.PostComment(ctx, "MM-12345", "PR created: https://github.com/example/pr/1")
	if err != nil {
		t.Fatalf("PostComment failed: %v", err)
	}

	if receivedMethod != http.MethodPost {
		t.Errorf("expected POST, got %s", receivedMethod)
	}
	if !strings.HasSuffix(receivedPath, "/rest/api/3/issue/MM-12345/comment") {
		t.Errorf("unexpected path: %s", receivedPath)
	}
	if receivedContentType != "application/json" {
		t.Errorf("expected Content-Type 'application/json', got %q", receivedContentType)
	}

	// Verify auth
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("dev@example.com:secret-token"))
	if receivedAuth != expectedAuth {
		t.Errorf("expected auth header %q, got %q", expectedAuth, receivedAuth)
	}

	// Verify body contains the comment text
	if !strings.Contains(string(receivedBody), "PR created") {
		t.Errorf("expected body to contain comment text, got: %s", string(receivedBody))
	}

	// Verify body is valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal(receivedBody, &parsed); err != nil {
		t.Errorf("expected valid JSON body, got parse error: %v", err)
	}
}

func TestJIRAFetcher_PostComment_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"errorMessages":["Comment body is required"]}`))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	err := fetcher.PostComment(ctx, "MM-12345", "test comment")
	if err == nil {
		t.Fatal("expected error for 400 response")
	}
}

func TestJIRAFetcher_Fetch_EmptyDescription(t *testing.T) {
	responseBody := jiraIssueResponse("MM-100", "No description ticket", "", nil)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(responseBody))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	ticket, err := fetcher.Fetch(ctx, "MM-100")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	if ticket.ID != "MM-100" {
		t.Errorf("expected ID 'MM-100', got %q", ticket.ID)
	}
	if ticket.Summary != "No description ticket" {
		t.Errorf("expected summary 'No description ticket', got %q", ticket.Summary)
	}
	if ticket.Description != "" {
		t.Errorf("expected empty description, got %q", ticket.Description)
	}
}

func TestJIRAFetcher_Fetch_NoComments(t *testing.T) {
	responseBody := jiraIssueResponse("MM-200", "Clean ticket", "Some description", nil)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(responseBody))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	ticket, err := fetcher.Fetch(ctx, "MM-200")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	if ticket.ID != "MM-200" {
		t.Errorf("expected ID 'MM-200', got %q", ticket.ID)
	}
	if len(ticket.Comments) != 0 {
		t.Errorf("expected 0 comments, got %d", len(ticket.Comments))
	}
}

func TestJIRAFetcher_Fetch_ContextCancelled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"key":"MM-1","fields":{"summary":"test"}}`))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "token",
		Client:   server.Client(),
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := fetcher.Fetch(ctx, "MM-1")
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestJIRAFetcher_Fetch_BasicAuthEncoding(t *testing.T) {
	var receivedAuth string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"key":"MM-1","fields":{"summary":"test","comment":{"comments":[]}}}`))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "user@company.com",
		APIToken: "token-with-special=chars+/",
		Client:   server.Client(),
	}

	ctx := context.Background()
	_, err := fetcher.Fetch(ctx, "MM-1")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("user@company.com:token-with-special=chars+/"))
	if receivedAuth != expectedAuth {
		t.Errorf("expected auth %q, got %q", expectedAuth, receivedAuth)
	}
}

func TestJIRAFetcher_TransitionTicket(t *testing.T) {
	var transitionReq map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/transitions") {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"transitions": []map[string]string{
					{"id": "21", "name": "In Review"},
					{"id": "31", "name": "Done"},
				},
			})
			return
		}
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/transitions") {
			json.NewDecoder(r.Body).Decode(&transitionReq)
			w.WriteHeader(204)
			return
		}
	}))
	defer srv.Close()

	f := &JIRAFetcher{BaseURL: srv.URL, Email: "a@b.com", APIToken: "tok", Client: srv.Client()}
	err := f.TransitionTicket(context.Background(), "MM-100", "In Review")
	if err != nil {
		t.Fatalf("TransitionTicket failed: %v", err)
	}

	// Verify the right transition ID was sent
	transition, ok := transitionReq["transition"].(map[string]interface{})
	if !ok {
		t.Fatal("expected transition in request body")
	}
	if transition["id"] != "21" {
		t.Errorf("expected transition ID '21', got %v", transition["id"])
	}
}

func TestJIRAFetcher_TransitionTicket_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"transitions": []map[string]string{
				{"id": "21", "name": "In Review"},
			},
		})
	}))
	defer srv.Close()

	f := &JIRAFetcher{BaseURL: srv.URL, Email: "a@b.com", APIToken: "tok", Client: srv.Client()}
	err := f.TransitionTicket(context.Background(), "MM-100", "Nonexistent")
	if err == nil {
		t.Fatal("expected error for unavailable transition")
	}
	if !strings.Contains(err.Error(), "not available") {
		t.Errorf("expected 'not available' in error, got %q", err.Error())
	}
}

func TestJIRAFetcher_TransitionTicket_CaseInsensitive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"transitions": []map[string]string{
					{"id": "21", "name": "In Review"},
				},
			})
			return
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()

	f := &JIRAFetcher{BaseURL: srv.URL, Email: "a@b.com", APIToken: "tok", Client: srv.Client()}
	err := f.TransitionTicket(context.Background(), "MM-100", "in review")
	if err != nil {
		t.Fatalf("TransitionTicket should match case-insensitively: %v", err)
	}
}

func TestJIRAFetcher_TransitionTicket_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	f := &JIRAFetcher{BaseURL: srv.URL, Email: "a@b.com", APIToken: "tok", Client: srv.Client()}
	err := f.TransitionTicket(context.Background(), "MM-100", "In Review")
	if err == nil {
		t.Fatal("expected error for API error response")
	}
}

func TestJIRAFetcher_Fetch_MultiParagraphDescription(t *testing.T) {
	// Test a more complex ADF structure with multiple paragraphs
	responseBody := `{
		"key": "MM-300",
		"fields": {
			"summary": "Complex description",
			"description": {
				"type": "doc",
				"version": 1,
				"content": [
					{
						"type": "paragraph",
						"content": [
							{"type": "text", "text": "First paragraph"}
						]
					},
					{
						"type": "paragraph",
						"content": [
							{"type": "text", "text": "Second paragraph"}
						]
					}
				]
			},
			"comment": {"comments": []}
		}
	}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(responseBody))
	}))
	defer server.Close()

	fetcher := &JIRAFetcher{
		BaseURL:  server.URL,
		Email:    "dev@example.com",
		APIToken: "token",
		Client:   server.Client(),
	}

	ctx := context.Background()
	ticket, err := fetcher.Fetch(ctx, "MM-300")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	if !strings.Contains(ticket.Description, "First paragraph") {
		t.Errorf("expected description to contain 'First paragraph', got %q", ticket.Description)
	}
	if !strings.Contains(ticket.Description, "Second paragraph") {
		t.Errorf("expected description to contain 'Second paragraph', got %q", ticket.Description)
	}
}
