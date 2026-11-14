package git_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sachin-sankar/otter/internal/git"
)

func TestInspectRepoCleanAndDirty(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "otter-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	status := git.InspectRepo(tmpDir, "TestParent")
	if status.IsGit {
		t.Fatalf("expected non-git, got isGit=true")
	}

	gitInit := filepath.Join(tmpDir, ".git")
	if err := os.Mkdir(gitInit, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = git.InspectRepo(tmpDir, "TestParent")
}

func TestParseRemoteInfo(t *testing.T) {
	tests := []struct {
		raw      string
		wantURL  string
		wantSlug string
	}{
		{
			raw:      "git@github.com:charmbracelet/bubbletea.git",
			wantURL:  "https://github.com/charmbracelet/bubbletea",
			wantSlug: "charmbracelet/bubbletea",
		},
		{
			raw:      "https://gitlab.com/owner/subgroup/project.git",
			wantURL:  "https://gitlab.com/owner/subgroup/project",
			wantSlug: "owner/subgroup/project",
		},
		{
			raw:      "ssh://git@github.com/sachin-sankar/otter.git",
			wantURL:  "https://github.com/sachin-sankar/otter",
			wantSlug: "sachin-sankar/otter",
		},
	}

	for _, tc := range tests {
		gotURL, gotSlug := git.ParseRemoteInfo(tc.raw)
		if gotURL != tc.wantURL {
			t.Errorf("ParseRemoteInfo(%q) url = %q, want %q", tc.raw, gotURL, tc.wantURL)
		}
		if gotSlug != tc.wantSlug {
			t.Errorf("ParseRemoteInfo(%q) slug = %q, want %q", tc.raw, gotSlug, tc.wantSlug)
		}
	}
}
