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
