package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sachin-sankar/otter/internal/config"
	"github.com/sachin-sankar/otter/internal/model"
)

func TestParseGroupingMode(t *testing.T) {
	tests := []struct {
		input string
		want  model.GroupingMode
	}{
		{"status", model.GroupStatus},
		{"Status", model.GroupStatus},
		{"directory", model.GroupDirectory},
		{"dir", model.GroupDirectory},
		{"none", model.GroupNone},
		{"invalid", model.GroupNone},
	}

	for _, tc := range tests {
		got := config.ParseGroupingMode(tc.input)
		if got != tc.want {
			t.Errorf("ParseGroupingMode(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestLoadAndSaveDefault(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "otter-config-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	origXDG := os.Getenv("XDG_CONFIG_HOME")
	defer os.Setenv("XDG_CONFIG_HOME", origXDG)

	os.Setenv("XDG_CONFIG_HOME", tmpDir)

	// File doesn't exist yet: Load should generate default file
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}

	if len(cfg.Directories) != 2 || cfg.Filter != "all" || cfg.Grouping != "none" {
		t.Errorf("unexpected default config: %+v", cfg)
	}

	expectedPath := filepath.Join(tmpDir, "otter", "config.toml")
	if _, err := os.Stat(expectedPath); os.IsNotExist(err) {
		t.Fatalf("expected config.toml to be created at %s", expectedPath)
	}

	// Modify config file and ensure Load reads modified values
	customTOML := `
directories = ["/tmp/testdir"]
columns = 3
filter = "dirty"
grouping = "status"
`
	if err := os.WriteFile(expectedPath, []byte(customTOML), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load failed after edit: %v", err)
	}

	if len(loaded.Directories) != 1 || loaded.Directories[0] != "/tmp/testdir" {
		t.Errorf("expected modified directory /tmp/testdir, got %v", loaded.Directories)
	}
	if loaded.Columns != 3 {
		t.Errorf("expected 3 columns, got %d", loaded.Columns)
	}
	if loaded.Filter != "dirty" {
		t.Errorf("expected filter dirty, got %s", loaded.Filter)
	}
	if loaded.Grouping != "status" {
		t.Errorf("expected grouping status, got %s", loaded.Grouping)
	}
}
