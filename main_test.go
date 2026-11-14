package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectRepoCleanAndDirty(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "otter-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Non-git folder
	status := inspectRepo(tmpDir, "TestParent")
	if status.IsGit {
		t.Fatalf("expected non-git, got isGit=true")
	}

	// Git init
	gitInit := filepath.Join(tmpDir, ".git")
	if err := os.Mkdir(gitInit, 0o755); err != nil {
		t.Fatal(err)
	}
	// Verify git status logic doesn't crash on invalid git
	_ = inspectRepo(tmpDir, "TestParent")
}

func TestTruncate(t *testing.T) {
	if truncate("hello world", 5) != "he..." {
		t.Errorf("unexpected truncate: %s", truncate("hello world", 5))
	}
	if truncate("short", 10) != "short" {
		t.Errorf("unexpected truncate: %s", truncate("short", 10))
	}
}

func TestGridCols(t *testing.T) {
	m := initialModel([]string{})
	m.width = 120
	autoCols := m.gridCols()
	if autoCols < 1 {
		t.Fatalf("expected at least 1 column, got %d", autoCols)
	}

	m.userCols = 4
	if m.gridCols() != 4 {
		t.Fatalf("expected user override 4, got %d", m.gridCols())
	}
}

func TestGroupingStrategies(t *testing.T) {
	repos := []RepoStatus{
		{DisplayName: "Deck/otter", ParentDir: "Deck", IsGit: true, IsClean: false},
		{DisplayName: "Deck/radish", ParentDir: "Deck", IsGit: true, IsClean: true},
		{DisplayName: "Projects/letterint", ParentDir: "Projects", IsGit: true, IsClean: true},
		{DisplayName: "Projects/nongit", ParentDir: "Projects", IsGit: false},
	}

	m := initialModel([]string{})
	m.repos = repos

	// None
	m.groupMode = GroupNone
	groupsNone := m.groupedRepos(repos)
	if len(groupsNone) != 1 || len(groupsNone[0].Repos) != 4 {
		t.Fatalf("expected 1 group with 4 repos, got %d groups", len(groupsNone))
	}

	// Status
	m.groupMode = GroupStatus
	groupsStatus := m.groupedRepos(repos)
	if len(groupsStatus) != 3 {
		t.Fatalf("expected 3 groups (dirty, clean, non-git), got %d", len(groupsStatus))
	}

	// Directory
	m.groupMode = GroupDirectory
	groupsDir := m.groupedRepos(repos)
	if len(groupsDir) != 2 {
		t.Fatalf("expected 2 groups (Deck, Projects), got %d", len(groupsDir))
	}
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
		gotURL, gotSlug := parseRemoteInfo(tc.raw)
		if gotURL != tc.wantURL {
			t.Errorf("parseRemoteInfo(%q) url = %q, want %q", tc.raw, gotURL, tc.wantURL)
		}
		if gotSlug != tc.wantSlug {
			t.Errorf("parseRemoteInfo(%q) slug = %q, want %q", tc.raw, gotSlug, tc.wantSlug)
		}
	}
}

func TestTerminalHyperlink(t *testing.T) {
	link := terminalHyperlink("https://github.com/foo/bar", "foo/bar")
	want := "\x1b]8;;https://github.com/foo/bar\x1b\\foo/bar\x1b]8;;\x1b\\"
	if link != want {
		t.Errorf("terminalHyperlink got %q, want %q", link, want)
	}

	empty := terminalHyperlink("", "plain")
	if empty != "plain" {
		t.Errorf("terminalHyperlink with empty url got %q, want %q", empty, "plain")
	}
}

func TestGitHubStatusFields(t *testing.T) {
	r := RepoStatus{
		DirPath:      "/home/test/otter",
		RemoteWebURL: "https://github.com/sachin-sankar/otter",
		RemoteSlug:   "sachin-sankar/otter",
		IsGitHub:     true,
		GHLoading:    true,
	}

	m := initialModel([]string{})
	m.repos = []RepoStatus{r}

	// Simulate ghStatsMsg arrival
	msg := ghStatsMsg{
		repoPath: "/home/test/otter",
		issues:   3,
		prs:      1,
		ok:       true,
	}

	newModel, _ := m.Update(msg)
	mod := newModel.(model)
	if mod.repos[0].GHLoading {
		t.Errorf("expected GHLoading false after update")
	}
	if !mod.repos[0].GHLoaded {
		t.Errorf("expected GHLoaded true after update")
	}
	if mod.repos[0].OpenIssues != 3 || mod.repos[0].OpenPRs != 1 {
		t.Errorf("expected 3 issues and 1 PR, got %d and %d", mod.repos[0].OpenIssues, mod.repos[0].OpenPRs)
	}
}
