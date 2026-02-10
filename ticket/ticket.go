package ticket

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type Ticket struct {
	ID          string
	Summary     string
	Description string
	Comments    []Comment
}

type Comment struct {
	Author string
	Body   string
}

type Fetcher interface {
	Fetch(ctx context.Context, ticketID string) (*Ticket, error)
	PostComment(ctx context.Context, ticketID string, comment string) error
	TransitionTicket(ctx context.Context, ticketID string, transitionName string) error
}

type JIRAFetcher struct {
	BaseURL  string
	Email    string
	APIToken string
	Client   *http.Client
}

func (f *JIRAFetcher) client() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return http.DefaultClient
}

func (f *JIRAFetcher) authHeader() string {
	creds := f.Email + ":" + f.APIToken
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(creds))
}

func (f *JIRAFetcher) Fetch(ctx context.Context, ticketID string) (*Ticket, error) {
	url := f.BaseURL + "/rest/api/3/issue/" + ticketID

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", f.authHeader())

	resp, err := f.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch issue: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JIRA API returned status %d", resp.StatusCode)
	}

	var issue jiraIssue
	if err := json.NewDecoder(resp.Body).Decode(&issue); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	t := &Ticket{
		ID:      issue.Key,
		Summary: issue.Fields.Summary,
	}

	if issue.Fields.Description != nil {
		t.Description = extractADFText(issue.Fields.Description)
	}

	for _, c := range issue.Fields.Comment.Comments {
		t.Comments = append(t.Comments, Comment{
			Author: c.Author.DisplayName,
			Body:   extractADFText(c.Body),
		})
	}

	return t, nil
}

func (f *JIRAFetcher) PostComment(ctx context.Context, ticketID string, comment string) error {
	url := f.BaseURL + "/rest/api/3/issue/" + ticketID + "/comment"

	body := map[string]interface{}{
		"body": map[string]interface{}{
			"type":    "doc",
			"version": 1,
			"content": []map[string]interface{}{
				{
					"type": "paragraph",
					"content": []map[string]interface{}{
						{
							"type": "text",
							"text": comment,
						},
					},
				},
			},
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal comment: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", f.authHeader())
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.client().Do(req)
	if err != nil {
		return fmt.Errorf("post comment: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("JIRA API returned status %d", resp.StatusCode)
	}

	return nil
}

func (f *JIRAFetcher) TransitionTicket(ctx context.Context, ticketID string, transitionName string) error {
	// Step 1: Get available transitions
	url := f.BaseURL + "/rest/api/3/issue/" + ticketID + "/transitions"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", f.authHeader())

	resp, err := f.client().Do(req)
	if err != nil {
		return fmt.Errorf("get transitions: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JIRA transitions API returned status %d", resp.StatusCode)
	}

	var result struct {
		Transitions []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"transitions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode transitions: %w", err)
	}

	// Step 2: Find matching transition (case-insensitive)
	var transitionID string
	for _, t := range result.Transitions {
		if strings.EqualFold(t.Name, transitionName) {
			transitionID = t.ID
			break
		}
	}
	if transitionID == "" {
		return fmt.Errorf("transition %q not available for %s", transitionName, ticketID)
	}

	// Step 3: Execute transition
	payload, _ := json.Marshal(map[string]interface{}{
		"transition": map[string]string{"id": transitionID},
	})
	req2, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create transition request: %w", err)
	}
	req2.Header.Set("Authorization", f.authHeader())
	req2.Header.Set("Content-Type", "application/json")

	resp2, err := f.client().Do(req2)
	if err != nil {
		return fmt.Errorf("execute transition: %w", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		return fmt.Errorf("JIRA transition API returned status %d", resp2.StatusCode)
	}
	return nil
}

// JIRA API response types

type jiraIssue struct {
	Key    string     `json:"key"`
	Fields jiraFields `json:"fields"`
}

type jiraFields struct {
	Summary     string                 `json:"summary"`
	Description map[string]interface{} `json:"description"`
	Comment     jiraCommentBlock       `json:"comment"`
}

type jiraCommentBlock struct {
	Comments []jiraComment `json:"comments"`
}

type jiraComment struct {
	Author jiraAuthor             `json:"author"`
	Body   map[string]interface{} `json:"body"`
}

type jiraAuthor struct {
	DisplayName string `json:"displayName"`
}

// extractADFText recursively extracts plain text from an Atlassian Document Format node.
func extractADFText(node map[string]interface{}) string {
	if node == nil {
		return ""
	}

	var parts []string

	if t, ok := node["type"].(string); ok && t == "text" {
		if text, ok := node["text"].(string); ok {
			return text
		}
	}

	if content, ok := node["content"].([]interface{}); ok {
		for _, child := range content {
			if childMap, ok := child.(map[string]interface{}); ok {
				text := extractADFText(childMap)
				if text != "" {
					parts = append(parts, text)
				}
			}
		}
	}

	return strings.Join(parts, "\n")
}
