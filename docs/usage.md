# Usage & Features

## Command-Line Usage

By default, `otter` reads target directories and options from `~/.config/otter/config.toml` (defaults to `~/Projects` and `~/Deck`):

```bash
# Default invocation (reads ~/.config/otter/config.toml)
otter

# Override with custom directories
otter ~/code ~/work ~/experiments
```

Paths supporting `~` or standard environment variables (`$HOME`) are automatically expanded.

## Configuration File (`config.toml`)

If no config exists, `otter` generates a default file at `$XDG_CONFIG_HOME/otter/config.toml` (or `~/.config/otter/config.toml`):

```toml
directories = [
    "~/Projects",
    "~/Deck"
]

columns = 0      # 0 for automatic responsive layout, 1-12 for fixed
filter = "all"   # "all", "dirty", "clean", "non-git"
grouping = "none"# "none", "status", "directory"
```

For complete details on all options and default values, see the [Configuration Guide](configuration.md).
## Interface Elements

### 1. Header Bar
- **Application Title**: Displayed prominently as `otter`.
- **Status Summary**: Displays total repository count alongside categorized breakdown:
  - Total scanned
  - Dirty repositories (uncommitted modifications, untracked files)
  - Clean repositories
  - Non-git folders
- **Filter Badge**: Shows currently active filter (`ALL`, `DIRTY`, `CLEAN`, `NON-GIT`).

### 2. Cards
Each card represents a discovered directory:
- **Header**: Folder display name (`<parent>/<project>`) with folder glyph `󰉋`. Active card is highlighted with accent color (`#00afff` / color 39) and a bold rounded border.
- **Status**:
  - ` Clean` in green for working trees with zero changes.
  - `󰅚 Uncommitted: +X/-Y` with untracked count `(N untracked)` in yellow for modified working trees.
  - `󰅙 Not a git repository` in muted gray for plain directories.
- **Remote**:
  - `󰊢 <owner>/<repo>` with clickable terminal hyperlink to the origin repository.
  - `󰞋 No remote origin` if unconfigured.
- **GitHub Stats (if `gh` CLI authenticated)**:
  - Displays live spinner `fetching gh stats...` while loading.
  - ` <issues>` in purple (NerdFont issue icon) and ` <prs>` in blue (NerdFont PR icon).
### 3. Controls & Keybindings

| Keybinding | Function | Description |
| --- | --- | --- |
| `h` / `←` | Move Left | Focus card to the left |
| `l` / `→` | Move Right | Focus card to the right |
| `k` / `↑` | Move Up | Focus card in previous row (`cursor - cols`) |
| `j` / `↓` | Move Down | Focus card in next row (`cursor + cols`) |
| `Home` | First | Focus first card |
| `End` / `G` | Last | Focus last card |
| `g` | Lazygit | Launch `lazygit` inside selected repository |
| `t` | Terminal | Open directory in `$TERMINAL` or spawn `$SHELL` |
| `o` | Open URL | Open remote origin web page in browser (`xdg-open`) |
| `+` / `=` | More Columns | Increase grid column count (up to 12) |
| `-` / `_` | Fewer Columns | Decrease grid column count (down to 1) |
| `[` / `]` | Group Mode | Cycle grouping (`NONE` → `GIT STATUS` → `DIRECTORY`) |
| `Tab` / `f` | Filter | Cycle through `ALL` → `DIRTY` → `CLEAN` → `NON-GIT` |
| `r` | Refresh | Re-scans all target folders concurrently |
| `q` / `Ctrl+c` | Quit | Exit `otter` |

### 4. Scrolling & Viewport
When the number of cards exceeds terminal height, the viewport automatically scrolls smoothly to ensure the currently selected card remains in view.
