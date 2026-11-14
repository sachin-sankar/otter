package ui_test

import (
	"testing"

	"github.com/sachin-sankar/otter/internal/model"
	"github.com/sachin-sankar/otter/internal/ui"
)

func TestTruncate(t *testing.T) {
	if ui.Truncate("hello world", 5) != "he..." {
		t.Errorf("unexpected truncate: %s", ui.Truncate("hello world", 5))
	}
	if ui.Truncate("short", 10) != "short" {
		t.Errorf("unexpected truncate: %s", ui.Truncate("short", 10))
	}
}

func TestTerminalHyperlink(t *testing.T) {
	link := ui.TerminalHyperlink("https://github.com/foo/bar", "foo/bar")
	want := "\x1b]8;;https://github.com/foo/bar\x1b\\foo/bar\x1b]8;;\x1b\\"
	if link != want {
		t.Errorf("TerminalHyperlink got %q, want %q", link, want)
	}

	empty := ui.TerminalHyperlink("", "plain")
	if empty != "plain" {
		t.Errorf("TerminalHyperlink with empty url got %q, want %q", empty, "plain")
	}
}

func TestGridCols(t *testing.T) {
	m := ui.NewAppModel([]string{})
	m.SetUserCols(4)
	if m.GridCols() != 4 {
		t.Fatalf("expected user override 4, got %d", m.GridCols())
	}
}

func TestGroupingStrategies(t *testing.T) {
	repos := []model.RepoStatus{
		{DisplayName: "Deck/otter", ParentDir: "Deck", IsGit: true, IsClean: false},
		{DisplayName: "Deck/radish", ParentDir: "Deck", IsGit: true, IsClean: true},
		{DisplayName: "Projects/letterint", ParentDir: "Projects", IsGit: true, IsClean: true},
		{DisplayName: "Projects/nongit", ParentDir: "Projects", IsGit: false},
	}

	m := ui.NewAppModel([]string{})

	// None
	groupsNone := m.GroupedRepos(repos)
	if len(groupsNone) != 1 || len(groupsNone[0].Repos) != 4 {
		t.Fatalf("expected 1 group with 4 repos, got %d groups", len(groupsNone))
	}
}
