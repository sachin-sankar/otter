# Architecture & Design

`otter` is structured cleanly into packages to enable `go install github.com/sachin-sankar/otter@latest` directly from GitHub while keeping domain logic decoupled from UI presentation.

## Package Structure

- `main.go`: Lightweight CLI entrypoint that parses directory arguments and starts the Bubbletea program.
- `internal/model/`: Shared types, including `RepoStatus`, `RepoGroup`, and `GroupingMode`.
- `internal/git/`: Git repository inspection (`InspectRepo`), directory discovery (`DiscoverDirectories`), concurrent batch scanner, remote URL parser (`ParseRemoteInfo`), and `gh` CLI stats fetcher.
- `internal/ui/`: Bubbletea application model (`AppModel`), 2D navigation, key handling, and Lipgloss view components (`RenderCard`, `RenderCards`, `RenderHeader`, `RenderFooter`).

## Core Components
```
                   +------------------------+
                   |       Init / Run       |
                   +-----------+------------+
                               |
                               v
                   +------------------------+
                   |   Directory Discovery  | (Reads target paths)
                   +-----------+------------+
                               |
                               v
                   +------------------------+
                   |  Concurrent Git Scan   | (Goroutines + Semaphore)
                   +-----------+------------+
                               |
                               v
+--------------------------------------------------------------+
|                        Bubble Tea Model                      |
|                                                              |
|   State:                                                     |
|     - repos: []RepoStatus                                    |
|     - cursor: int                                            |
|     - filter: "all" | "dirty" | "clean" | "non-git"          |
|     - viewport: bubbles/viewport                             |
|                                                              |
|   Update:                                                    |
|     - KeyMsg (Navigation: ←→↑↓, Filter, Refresh, Quit)       |
|     - WindowSizeMsg (Calculates responsive cols & card width)|
|     - allScannedMsg (Populates repos & updates view)         |
|                                                              |
|   View:                                                      |
|     - Header (otter title, counts, active filter badge)      |
|     - Viewport (Rendered card grid via Lipgloss)             |
|     - Footer (Keybinding help)                               |
+--------------------------------------------------------------+
```

## Repository Inspection (`inspectRepo`)

For each subdirectory found in the target folders:
1. **Repository Check**: Checks for existence of `.git` folder or executes `git rev-parse --is-inside-work-tree`.
2. **Status Evaluation**:
   - Executes `git status --porcelain`. Empty output indicates a clean repo (` Clean`).
   - If uncommitted changes exist, parses line diffs from `git diff HEAD --numstat` for total insertions and deletions.
   - Counts untracked files with `git ls-files --others --exclude-standard`.
3. **Remote Origin**:
   - Executes `git remote get-url origin` to fetch configured tracking endpoint.
4. **Concurrency**:
   - Scans run concurrently across repositories using a worker pool with a concurrency limit of 8 (`chan struct{}`) to prevent process and file descriptor exhaustion.

## Card Grid Layout & Rendering

- **Column Computation**: `gridCols()` evaluates `viewport.Width / (cardWidth + margin)`. As terminal width increases, the layout scales from 1 column up to multiple columns.
- **Card Sizing**: Card width expands dynamically to fill remaining terminal width cleanly.
- **Row Packaging**: Cards are rendered individually with Lipgloss and grouped into horizontal rows (`lipgloss.JoinHorizontal`), then stacked vertically (`lipgloss.JoinVertical`).
- **2D Navigation**:
  - Horizontal (`h`/`l`/left/right): adjusts cursor by `±1`.
  - Vertical (`j`/`k`/up/down): adjusts cursor by `±cols`.
  - Viewport offset automatically tracks the focused card's row index to keep the active card in view.
