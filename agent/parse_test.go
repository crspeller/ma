package agent

import (
	"reflect"
	"testing"
)

func TestParsePRURLs(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "single PR URL",
			input: "Created PR: https://github.com/mattermost/mattermost/pull/12345",
			want:  []string{"https://github.com/mattermost/mattermost/pull/12345"},
		},
		{
			name:  "multiple PR URLs",
			input: "PRs:\nhttps://github.com/mattermost/mattermost/pull/100\nhttps://github.com/mattermost/enterprise/pull/200",
			want:  []string{"https://github.com/mattermost/mattermost/pull/100", "https://github.com/mattermost/enterprise/pull/200"},
		},
		{
			name:  "duplicate PR URLs",
			input: "PR: https://github.com/org/repo/pull/1 and also https://github.com/org/repo/pull/1",
			want:  []string{"https://github.com/org/repo/pull/1"},
		},
		{
			name:  "no PR URLs",
			input: "No PRs were created.",
			want:  nil,
		},
		{
			name:  "PR URL embedded in text",
			input: "Done! See https://github.com/mattermost/mattermost/pull/999 for the changes.",
			want:  []string{"https://github.com/mattermost/mattermost/pull/999"},
		},
		{
			name:  "empty string",
			input: "",
			want:  nil,
		},
		{
			name:  "non-github URL",
			input: "See https://gitlab.com/org/repo/pull/1",
			want:  nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParsePRURLs(tt.input)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParsePRURLs() = %v, want %v", got, tt.want)
			}
		})
	}
}
