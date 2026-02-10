package main

import (
	"strings"
	"testing"
)

func TestParseDBList(t *testing.T) {
	// Sample output from psql -lqt
	output := ` mattermost_test | mmuser | UTF8     | en_US.utf8 | en_US.utf8 |
 mm_ws_feature   | mmuser | UTF8     | en_US.utf8 | en_US.utf8 |
 postgres        | mmuser | UTF8     | en_US.utf8 | en_US.utf8 |
 template0       | mmuser | UTF8     | en_US.utf8 | en_US.utf8 |
 template1       | mmuser | UTF8     | en_US.utf8 | en_US.utf8 |
`

	tests := []struct {
		name string
		want bool
	}{
		{"mattermost_test", true},
		{"mm_ws_feature", true},
		{"postgres", true},
		{"nonexistent", false},
		{"mm_ws", false}, // partial match should not match
		{"template0", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseDBList(output, tt.name); got != tt.want {
				t.Errorf("parseDBList(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestParseDBList_Empty(t *testing.T) {
	if parseDBList("", "anything") {
		t.Error("expected false for empty output")
	}
}

func TestDropDatabase_ProtectedDBs(t *testing.T) {
	for _, name := range []string{"postgres", "template0", "template1", "mattermost_test"} {
		t.Run(name, func(t *testing.T) {
			err := dropDatabase(name)
			if err == nil {
				t.Fatal("expected error for protected database")
			}
			if !strings.Contains(err.Error(), "protected") {
				t.Errorf("error = %q, want mention of protected", err)
			}
		})
	}
}

func TestDropDatabase_NonWorkspacePrefix(t *testing.T) {
	err := dropDatabase("some_other_db")
	if err == nil {
		t.Fatal("expected error for non-workspace database")
	}
	if !strings.Contains(err.Error(), "not a workspace database") {
		t.Errorf("error = %q, want mention of not a workspace database", err)
	}
}
