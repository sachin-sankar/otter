# otter

A terminal user interface (TUI) to monitor git status across multiple project directories in a card grid. Built in Go with [Bubbletea](https://github.com/charmbracelet/bubbletea) and [Lipgloss](https://github.com/charmbracelet/lipgloss).

## Features

- **Responsive Card Grid**: Repositories render as status cards with automatic multi-column wrapping based on terminal dimensions.
- **Git Status Scanning**: Displays clean status, staged/unstaged line diffs (`+add/-del`), untracked file counts, and remote origin URLs.
- **GitHub CLI Integration**: If `gh` is available, asynchronously queries and displays open issues (``) and open pull requests (``) with live loading indicator.
- **2D Grid Navigation**: Move smoothly between cards using arrow keys or `hjkl` with viewport tracking.
- **Grouping**: Group cards by git status, parent directory, or none (`[` / `]`).
- **Card Actions**: Open `lazygit` (`g`), terminal (`t`), or browse remote URL (`o`).
- **Filters**: Quickly filter repositories by status (`ALL`, `DIRTY`, `CLEAN`, `NON-GIT`).
- **Parallel Scanning**: Scans directories concurrently with bounded concurrency.
- **Custom Targets**: Default targets are `~/Projects` and `~/Deck`, or pass any directories as arguments.

## Quick Start

### Prerequisites

- Go 1.21+
- `git` in PATH

### Installation

Install directly using `go install`:

```bash
go install github.com/sachin-sankar/otter@latest
```

### Build & Run Locally

```bash
# Run directly
go run .

# Or scan custom directories
go run . ~/src ~/work

# Build binary
just build
# Binary is placed in build/otter
./build/otter

Using [`just`](https://github.com/casey/just):

```bash
just run
just build
just test
```

## Keybindings

| Key | Action |
| --- | --- |
| `←` / `h`, `→` / `l` | Navigate left / right |
| `↑` / `k`, `↓` / `j` | Navigate up / down |
| `Home`, `End` / `G` | Jump to first / last card |
| `+` / `=` | Increase grid column count |
| `-` / `_` | Decrease grid column count |
| `[` / `]` | Cycle grouping strategy (`NONE` → `GIT STATUS` → `DIRECTORY`) |
| `g` | Open `lazygit` in the selected repository |
| `t` | Open selected directory in `$TERMINAL` (or `$SHELL`) |
| `o` | Open remote origin in browser via `xdg-open` |
| `Tab` / `f` | Cycle filter (`ALL` → `DIRTY` → `CLEAN` → `NON-GIT`) |
| `r` | Refresh repository scans |
| `q` / `Ctrl+c` | Quit |

## Documentation

Full documentation lives in [`docs/`](docs/):
- [Architecture & Design](docs/architecture.md)
- [Usage & Navigation](docs/usage.md)
