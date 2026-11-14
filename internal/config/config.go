package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/sachin-sankar/otter/internal/model"
)

// Config represents user-configurable settings in config.toml.
type Config struct {
	Directories []string `toml:"directories"`
	Columns     int      `toml:"columns"`
	Filter      string   `toml:"filter"`
	Grouping    string   `toml:"grouping"`
}

// DefaultConfig returns baseline configuration.
func DefaultConfig() Config {
	return Config{
		Directories: []string{"~/Projects", "~/Deck"},
		Columns:     0, // 0 means automatic calculation based on terminal width
		Filter:      "all",
		Grouping:    "none",
	}
}

// ConfigPath returns the standard XDG path for otter's config.toml.
func ConfigPath() string {
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			configHome = filepath.Join(home, ".config")
		} else {
			configHome = ".config"
		}
	}
	return filepath.Join(configHome, "otter", "config.toml")
}

// Load loads config.toml if it exists, or creates one with defaults under XDG path.
func Load() (Config, error) {
	cfg := DefaultConfig()
	path := ConfigPath()

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// Generate default config.toml
			_ = SaveDefault(path, cfg)
			return cfg, nil
		}
		return cfg, err
	}

	if err := toml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("error parsing %s: %w", path, err)
	}

	if len(cfg.Directories) == 0 {
		cfg.Directories = []string{"~/Projects", "~/Deck"}
	}
	if cfg.Filter == "" {
		cfg.Filter = "all"
	}
	if cfg.Grouping == "" {
		cfg.Grouping = "none"
	}

	return cfg, nil
}

// SaveDefault writes the default config.toml file with comments explaining options.
func SaveDefault(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	template := `# otter configuration file

# Target directories to scan for git repositories
directories = [
    "~/Projects",
    "~/Deck"
]

# Grid column count: 0 for automatic responsive layout, or 1-12 for fixed columns
columns = 0

# Default filter on startup: "all", "dirty", "clean", or "non-git"
filter = "all"

# Default grouping mode on startup: "none", "status", or "directory"
grouping = "none"
`
	return os.WriteFile(path, []byte(template), 0o644)
}

// ParseGroupingMode maps a config string ("none", "status", "directory") to model.GroupingMode.
func ParseGroupingMode(s string) model.GroupingMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "status":
		return model.GroupStatus
	case "directory", "dir":
		return model.GroupDirectory
	default:
		return model.GroupNone
	}
}
