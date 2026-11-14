# Configuration Guide

`otter` uses a TOML configuration file to customize repository search paths and initial display preferences.

## File Location

`otter` follows the [XDG Base Directory Specification](https://specifications.freedesktop.org/basedir-spec/basedir-spec-latest.html):

| Platform | Default Path |
| --- | --- |
| Linux / BSD | `$XDG_CONFIG_HOME/otter/config.toml` or `~/.config/otter/config.toml` |
| macOS | `~/.config/otter/config.toml` |
| Custom | Set `XDG_CONFIG_HOME` to any preferred path |

If no configuration file is found when `otter` launches, it automatically generates a default file populated with standard settings.

## Configuration Options

Below is an annotated reference of all available options:

```toml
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
```

### Options Reference Table

| Key | Type | Default | Allowed Values | Description |
| --- | --- | --- | --- | --- |
| `directories` | `array of strings` | `["~/Projects", "~/Deck"]` | Any valid directory paths | List of parent folders whose immediate subdirectories will be inspected for git repositories. Supports `~` and `$VAR` expansion. Overridden if paths are passed via CLI arguments. |
| `columns` | `integer` | `0` | `0` to `12` | Controls initial grid column count. `0` enables automatic responsive wrapping based on terminal width. Values `1` through `12` lock the layout to a fixed number of columns (can still be adjusted at runtime with `+`/`-`). |
| `filter` | `string` | `"all"` | `"all"`, `"dirty"`, `"clean"`, `"non-git"` | Starting repository filter applied when `otter` launches. Can be toggled at runtime via `Tab` or `f`. |
| `grouping` | `string` | `"none"` | `"none"`, `"status"`, `"directory"` | Starting organization mode for repository cards. Can be toggled at runtime via `[` and `]`. |

---

## Detailed Option Descriptions

### `directories`
- Paths can be absolute (e.g. `"/home/user/workspace"`) or relative to the home directory (`"~/src"`).
- Any environment variables present in paths (such as `"$HOME/code"`) are resolved on launch.
- If command-line arguments are provided (e.g., `otter ~/repo1 ~/repo2`), they take precedence over this list for that session.

### `columns`
- **Auto mode (`0`)**: `otter` dynamically calculates how many 36-character cards fit across your terminal window, wrapping automatically on resize.
- **Fixed mode (`1` - `12`)**: Forces a specific column count. Card width expands or shrinks to evenly fill the horizontal space.

### `filter`
- `"all"`: Displays all discovered directories.
- `"dirty"`: Displays only git repositories with uncommitted additions/deletions or untracked files.
- `"clean"`: Displays only git repositories with working trees free of modifications.
- `"non-git"`: Displays folders that do not contain a `.git` worktree.

### `grouping`
- `"none"`: Displays repositories in a continuous, flat grid.
- `"status"`: Partitions cards into categorized blocks:
  - `󰅚 DIRTY`
  - ` CLEAN`
  - `󰅙 NON-GIT`
- `"directory"`: Groups repositories by their parent directory path (e.g., `PROJECTS`, `DECK`).
