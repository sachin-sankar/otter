package ui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sachin-sankar/otter/internal/git"
	"github.com/sachin-sankar/otter/internal/model"
)

// Messages
type (
	batchScanMsg struct {
		items []git.ItemToScan
	}
	allScannedMsg struct {
		results []model.RepoStatus
	}
	actionFinishedMsg struct {
		err error
	}
	ghStatsMsg struct {
		repoPath string
		issues   int
		prs      int
		ok       bool
	}
)

// AppModel is the primary Bubbletea model for otter.
type AppModel struct {
	targetDirs   []string
	repos        []model.RepoStatus
	cursor       int
	scanning     bool
	scannedCount int
	totalCount   int
	spinner      spinner.Model
	viewport     viewport.Model
	ready        bool
	width        int
	height       int
	filter       string // "all", "dirty", "clean", "non-git"
	userCols     int    // Manual column override, 0 for auto
	groupMode    model.GroupingMode
	actionMsg    string
}

// AppOptions configures the initial AppModel state.
type AppOptions struct {
	TargetDirs []string
	UserCols   int
	Filter     string
	GroupMode  model.GroupingMode
}

// NewAppModel initializes an AppModel.
func NewAppModel(targetDirs []string) AppModel {
	return NewAppModelWithOptions(AppOptions{
		TargetDirs: targetDirs,
		Filter:     "all",
		GroupMode:  model.GroupNone,
	})
}

// NewAppModelWithOptions initializes an AppModel with custom initial options.
func NewAppModelWithOptions(opts AppOptions) AppModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))

	filter := opts.Filter
	if filter == "" {
		filter = "all"
	}

	return AppModel{
		targetDirs: opts.TargetDirs,
		repos:      []model.RepoStatus{},
		cursor:     0,
		scanning:   true,
		spinner:    s,
		filter:     filter,
		userCols:   opts.UserCols,
		groupMode:  opts.GroupMode,
	}
}

// Init triggers initial spinner ticking and directory scanning.
func (m AppModel) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		startScanWorker(m.targetDirs),
	)
}

func startScanWorker(targetDirs []string) tea.Cmd {
	return func() tea.Msg {
		items := git.DiscoverDirectories(targetDirs)
		return batchScanMsg{items: items}
	}
}

func executeAllScans(items []git.ItemToScan) tea.Cmd {
	return func() tea.Msg {
		results := git.ScanAllConcurrent(items, 8)
		return allScannedMsg{results: results}
	}
}

func fetchGHStatsCmd(repoPath, slug string) tea.Cmd {
	return func() tea.Msg {
		issues, prs, ok := git.FetchGitHubStats(slug)
		return ghStatsMsg{
			repoPath: repoPath,
			issues:   issues,
			prs:      prs,
			ok:       ok,
		}
	}
}

// GridCols computes the number of columns to display.
func (m AppModel) GridCols() int {
	if m.userCols > 0 {
		return m.userCols
	}
	cardW := 38
	if m.width <= 0 {
		return 1
	}
	cols := m.width / (cardW + 2)
	if cols < 1 {
		return 1
	}
	return cols
}

// SetUserCols allows setting a manual column override.
func (m *AppModel) SetUserCols(cols int) {
	m.userCols = cols
}

// GroupedRepos organizes repositories according to GroupingMode.
func (m AppModel) GroupedRepos(repos []model.RepoStatus) []model.RepoGroup {
	if len(repos) == 0 {
		return nil
	}

	switch m.groupMode {
	case model.GroupStatus:
		var dirty, clean, nonGit []model.RepoStatus
		for _, r := range repos {
			if !r.IsGit {
				nonGit = append(nonGit, r)
			} else if r.IsClean {
				clean = append(clean, r)
			} else {
				dirty = append(dirty, r)
			}
		}
		var res []model.RepoGroup
		if len(dirty) > 0 {
			res = append(res, model.RepoGroup{Title: fmt.Sprintf("󰅚 DIRTY (%d)", len(dirty)), Repos: dirty})
		}
		if len(clean) > 0 {
			res = append(res, model.RepoGroup{Title: fmt.Sprintf(" CLEAN (%d)", len(clean)), Repos: clean})
		}
		if len(nonGit) > 0 {
			res = append(res, model.RepoGroup{Title: fmt.Sprintf("󰅙 NON-GIT (%d)", len(nonGit)), Repos: nonGit})
		}
		return res

	case model.GroupDirectory:
		groupsMap := make(map[string][]model.RepoStatus)
		var order []string
		for _, r := range repos {
			p := r.ParentDir
			if p == "" {
				p = "Other"
			}
			if _, exists := groupsMap[p]; !exists {
				order = append(order, p)
			}
			groupsMap[p] = append(groupsMap[p], r)
		}
		var res []model.RepoGroup
		for _, p := range order {
			list := groupsMap[p]
			res = append(res, model.RepoGroup{Title: fmt.Sprintf("󰉋 %s (%d)", strings.ToUpper(p), len(list)), Repos: list})
		}
		return res

	default: // GroupNone
		return []model.RepoGroup{{Title: "", Repos: repos}}
	}
}

// GetVisibleGroups returns groups after applying the current filter.
func (m AppModel) GetVisibleGroups() []model.RepoGroup {
	var filtered []model.RepoStatus
	if m.filter == "all" {
		filtered = m.repos
	} else {
		for _, r := range m.repos {
			switch m.filter {
			case "dirty":
				if r.IsGit && !r.IsClean {
					filtered = append(filtered, r)
				}
			case "clean":
				if r.IsGit && r.IsClean {
					filtered = append(filtered, r)
				}
			case "non-git":
				if !r.IsGit {
					filtered = append(filtered, r)
				}
			}
		}
	}
	return m.GroupedRepos(filtered)
}

// FilteredRepos returns a flattened slice of visible repositories.
func (m AppModel) FilteredRepos() []model.RepoStatus {
	groups := m.GetVisibleGroups()
	var flattened []model.RepoStatus
	for _, g := range groups {
		flattened = append(flattened, g.Repos...)
	}
	return flattened
}

func (m *AppModel) ensureVisible() {
	if !m.ready {
		return
	}
	m.updateViewportContent()

	cols := m.GridCols()
	if cols <= 0 {
		cols = 1
	}

	targetY := 0
	groups := m.GetVisibleGroups()
	currentIndex := 0
	found := false

	for _, g := range groups {
		if g.Title != "" {
			targetY += 2
		}
		groupRows := (len(g.Repos) + cols - 1) / cols
		if m.cursor >= currentIndex && m.cursor < currentIndex+len(g.Repos) {
			rowInGroup := (m.cursor - currentIndex) / cols
			targetY += rowInGroup * 7
			found = true
			break
		}
		targetY += groupRows * 7
		currentIndex += len(g.Repos)
	}

	if !found {
		return
	}

	if targetY < m.viewport.YOffset {
		m.viewport.SetYOffset(targetY)
	} else if targetY+7 > m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(targetY + 7 - m.viewport.Height)
	}
}

func (m *AppModel) updateViewportContent() {
	if !m.ready {
		return
	}
	content := RenderCards(m.GetVisibleGroups(), m.cursor, m.width, m.GridCols(), m.scanning, m.spinner.View())
	m.viewport.SetContent(content)
}

// Update processes Bubbletea events.
func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, key.NewBinding(key.WithKeys("q", "ctrl+c"))):
			return m, tea.Quit

		case key.Matches(msg, key.NewBinding(key.WithKeys("left", "h"))):
			if m.cursor > 0 {
				m.cursor--
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("right", "l"))):
			visible := len(m.FilteredRepos())
			if m.cursor < visible-1 {
				m.cursor++
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("up", "k"))):
			cols := m.GridCols()
			if m.cursor-cols >= 0 {
				m.cursor -= cols
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("down", "j"))):
			cols := m.GridCols()
			visible := len(m.FilteredRepos())
			if m.cursor+cols < visible {
				m.cursor += cols
				m.ensureVisible()
			} else if m.cursor < visible-1 {
				m.cursor = visible - 1
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("r"))):
			if !m.scanning {
				m.scanning = true
				m.repos = nil
				m.cursor = 0
				cmds = append(cmds, m.spinner.Tick, startScanWorker(m.targetDirs))
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("tab", "f"))):
			switch m.filter {
			case "all":
				m.filter = "dirty"
			case "dirty":
				m.filter = "clean"
			case "clean":
				m.filter = "non-git"
			default:
				m.filter = "all"
			}
			m.cursor = 0
			m.updateViewportContent()

		case key.Matches(msg, key.NewBinding(key.WithKeys("home"))):
			m.cursor = 0
			m.ensureVisible()

		case key.Matches(msg, key.NewBinding(key.WithKeys("end", "G"))):
			visible := len(m.FilteredRepos())
			if visible > 0 {
				m.cursor = visible - 1
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("+", "="))):
			current := m.GridCols()
			if current < 12 {
				m.userCols = current + 1
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("-", "_"))):
			current := m.GridCols()
			if current > 1 {
				m.userCols = current - 1
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("]"))):
			m.groupMode = (m.groupMode + 1) % 3
			m.cursor = 0
			m.ensureVisible()

		case key.Matches(msg, key.NewBinding(key.WithKeys("["))):
			m.groupMode = (m.groupMode + 2) % 3
			m.cursor = 0
			m.ensureVisible()

		case key.Matches(msg, key.NewBinding(key.WithKeys("g"))):
			repos := m.FilteredRepos()
			if m.cursor >= 0 && m.cursor < len(repos) {
				target := repos[m.cursor]
				if !target.IsGit {
					m.actionMsg = "Not a git repository"
				} else {
					binPath, err := exec.LookPath("lazygit")
					if err != nil {
						m.actionMsg = "lazygit not found in PATH"
					} else {
						c := exec.Command(binPath)
						c.Dir = target.DirPath
						return m, tea.ExecProcess(c, func(err error) tea.Msg {
							return actionFinishedMsg{err: err}
						})
					}
				}
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("t"))):
			repos := m.FilteredRepos()
			if m.cursor >= 0 && m.cursor < len(repos) {
				target := repos[m.cursor]
				term := os.Getenv("TERMINAL")
				if term != "" {
					c := exec.Command(term)
					c.Dir = target.DirPath
					return m, tea.ExecProcess(c, func(err error) tea.Msg {
						return actionFinishedMsg{err: err}
					})
				}
				shell := os.Getenv("SHELL")
				if shell == "" {
					shell = "/bin/sh"
				}
				c := exec.Command(shell)
				c.Dir = target.DirPath
				return m, tea.ExecProcess(c, func(err error) tea.Msg {
					return actionFinishedMsg{err: err}
				})
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("o"))):
			repos := m.FilteredRepos()
			if m.cursor >= 0 && m.cursor < len(repos) {
				target := repos[m.cursor]
				if target.HasRemote && target.RemoteWebURL != "" {
					c := exec.Command("xdg-open", target.RemoteWebURL)
					if err := c.Start(); err != nil {
						m.actionMsg = fmt.Sprintf("Failed to open browser: %v", err)
					} else {
						m.actionMsg = fmt.Sprintf("Opened %s in browser", target.RemoteSlug)
					}
				} else {
					m.actionMsg = "No remote URL available"
				}
			}
		}

	case actionFinishedMsg:
		if msg.err != nil {
			m.actionMsg = fmt.Sprintf("Action error: %v", msg.err)
		} else {
			m.actionMsg = ""
		}
		return m, startScanWorker(m.targetDirs)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		headerHeight := 4
		footerHeight := 3
		verticalMargin := headerHeight + footerHeight

		if !m.ready {
			m.viewport = viewport.New(msg.Width, msg.Height-verticalMargin)
			m.viewport.YPosition = headerHeight
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
			m.viewport.Height = msg.Height - verticalMargin
		}
		m.updateViewportContent()

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

		stillLoadingGH := false
		for _, r := range m.repos {
			if r.GHLoading {
				stillLoadingGH = true
				break
			}
		}
		if stillLoadingGH || m.scanning {
			m.updateViewportContent()
		}

	case batchScanMsg:
		m.totalCount = len(msg.items)
		cmds = append(cmds, executeAllScans(msg.items))

	case allScannedMsg:
		m.repos = msg.results
		m.scanning = false
		m.cursor = 0
		m.updateViewportContent()

		if _, err := exec.LookPath("gh"); err == nil {
			for _, r := range m.repos {
				if r.IsGitHub && r.RemoteSlug != "" {
					cmds = append(cmds, fetchGHStatsCmd(r.DirPath, r.RemoteSlug))
				}
			}
		}

	case ghStatsMsg:
		for i := range m.repos {
			if m.repos[i].DirPath == msg.repoPath {
				m.repos[i].GHLoading = false
				if msg.ok {
					m.repos[i].GHLoaded = true
					m.repos[i].OpenIssues = msg.issues
					m.repos[i].OpenPRs = msg.prs
				}
				break
			}
		}
		m.updateViewportContent()
	}

	return m, tea.Batch(cmds...)
}

// View returns the rendered terminal UI.
func (m AppModel) View() string {
	if !m.ready {
		return "\n  Initializing..."
	}

	header := RenderHeader(m.repos, m.scanning, m.spinner.View(), m.filter, m.groupMode, m.actionMsg, m.width)
	footer := RenderFooter()

	return fmt.Sprintf("%s%s\n%s", header, m.viewport.View(), footer)
}
