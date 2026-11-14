package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Repository status representation
type RepoStatus struct {
	DirPath        string
	DisplayName    string
	ParentDir      string
	IsGit          bool
	IsClean        bool
	Additions      int
	Deletions      int
	UntrackedCount int
	RemoteURL      string
	RemoteWebURL   string
	RemoteSlug     string
	HasRemote      bool
	IsGitHub       bool
	GHLoading      bool
	GHLoaded       bool
	OpenIssues     int
	OpenPRs        int
	Err            error
}

type scanStartedMsg struct {
	Total int
}

type repoScannedMsg struct {
	Index  int
	Status RepoStatus
}

type (
	scanCompleteMsg   struct{}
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

type GroupingMode int

const (
	GroupNone GroupingMode = iota
	GroupStatus
	GroupDirectory
)

func (g GroupingMode) String() string {
	switch g {
	case GroupStatus:
		return "GIT STATUS"
	case GroupDirectory:
		return "DIRECTORY"
	default:
		return "NONE"
	}
}

type RepoGroup struct {
	Title string
	Repos []RepoStatus
}

type model struct {
	targetDirs   []string
	repos        []RepoStatus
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
	groupMode    GroupingMode
	actionMsg    string
}

func initialModel(targetDirs []string) model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))

	return model{
		targetDirs: targetDirs,
		repos:      []RepoStatus{},
		cursor:     0,
		scanning:   true,
		spinner:    s,
		filter:     "all",
		groupMode:  GroupNone,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		startScanWorker(m.targetDirs),
	)
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	if path == "~" {
		home, err := os.UserHomeDir()
		if err == nil {
			return home
		}
	}
	return os.ExpandEnv(path)
}

func inspectRepo(fullPath string, parentDir string) RepoStatus {
	displayName := fmt.Sprintf("%s/%s", parentDir, filepath.Base(fullPath))
	res := RepoStatus{
		DirPath:     fullPath,
		DisplayName: displayName,
		ParentDir:   parentDir,
	}

	gitDir := filepath.Join(fullPath, ".git")
	if info, err := os.Stat(gitDir); err != nil || (!info.IsDir() && !strings.HasSuffix(info.Name(), ".git")) {
		// Check if it's a git repo or worktree/file
		cmd := exec.Command("git", "-C", fullPath, "rev-parse", "--is-inside-work-tree")
		if err := cmd.Run(); err != nil {
			res.IsGit = false
			return res
		}
	}

	res.IsGit = true

	// Check git status --porcelain
	statusCmd := exec.Command("git", "-C", fullPath, "status", "--porcelain")
	statusOut, err := statusCmd.Output()
	if err != nil {
		res.Err = err
		return res
	}

	trimmedStatus := strings.TrimSpace(string(statusOut))
	if len(trimmedStatus) == 0 {
		res.IsClean = true
	} else {
		res.IsClean = false

		// git diff HEAD --numstat
		diffCmd := exec.Command("git", "-C", fullPath, "diff", "HEAD", "--numstat")
		diffOut, _ := diffCmd.Output()
		scanner := bufio.NewScanner(bytes.NewReader(diffOut))
		var totalAdd, totalDel int
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) >= 2 {
				if add, err := strconv.Atoi(fields[0]); err == nil {
					totalAdd += add
				}
				if del, err := strconv.Atoi(fields[1]); err == nil {
					totalDel += del
				}
			}
		}
		res.Additions = totalAdd
		res.Deletions = totalDel

		// Untracked files count
		untrackedCmd := exec.Command("git", "-C", fullPath, "ls-files", "--others", "--exclude-standard")
		untrackedOut, _ := untrackedCmd.Output()
		lines := strings.Split(strings.TrimSpace(string(untrackedOut)), "\n")
		var untracked int
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				untracked++
			}
		}
		res.UntrackedCount = untracked
	}

	// Remote URL
	remoteCmd := exec.Command("git", "-C", fullPath, "remote", "get-url", "origin")
	remoteOut, err := remoteCmd.Output()
	if err == nil {
		remote := strings.TrimSpace(string(remoteOut))
		if remote != "" {
			res.HasRemote = true
			res.RemoteURL = remote
			res.RemoteWebURL, res.RemoteSlug = parseRemoteInfo(remote)
			if strings.Contains(strings.ToLower(res.RemoteWebURL), "github.com") {
				res.IsGitHub = true
				res.GHLoading = true
			}
		}
	}

	return res
}

func fetchGHStats(repoPath, slug string) tea.Cmd {
	return func() tea.Msg {
		parts := strings.Split(slug, "/")
		if len(parts) != 2 {
			return ghStatsMsg{repoPath: repoPath, ok: false}
		}
		owner, name := parts[0], parts[1]
		query := `query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { issues(states: OPEN) { totalCount } pullRequests(states: OPEN) { totalCount } } }`
		cmd := exec.Command("gh", "api", "graphql", "-F", "owner="+owner, "-F", "name="+name, "-f", "query="+query)
		out, err := cmd.Output()
		if err != nil {
			return ghStatsMsg{repoPath: repoPath, ok: false}
		}

		var resp struct {
			Data struct {
				Repository struct {
					Issues struct {
						TotalCount int `json:"totalCount"`
					} `json:"issues"`
					PullRequests struct {
						TotalCount int `json:"totalCount"`
					} `json:"pullRequests"`
				} `json:"repository"`
			} `json:"data"`
		}
		if err := json.Unmarshal(out, &resp); err != nil {
			return ghStatsMsg{repoPath: repoPath, ok: false}
		}

		return ghStatsMsg{
			repoPath: repoPath,
			issues:   resp.Data.Repository.Issues.TotalCount,
			prs:      resp.Data.Repository.PullRequests.TotalCount,
			ok:       true,
		}
	}
}

func parseRemoteInfo(rawURL string) (webURL string, slug string) {
	// Normalize ssh: git@github.com:owner/repo.git -> https://github.com/owner/repo
	clean := strings.TrimSpace(rawURL)
	clean = strings.TrimSuffix(clean, ".git")

	if strings.HasPrefix(clean, "git@") {
		parts := strings.SplitN(clean[4:], ":", 2)
		if len(parts) == 2 {
			host := parts[0]
			path := strings.TrimPrefix(parts[1], "/")
			webURL = fmt.Sprintf("https://%s/%s", host, path)
			slug = path
			return webURL, slug
		}
	}

	if strings.HasPrefix(clean, "https://") || strings.HasPrefix(clean, "http://") {
		webURL = clean
		// extract host/owner/repo -> slug is owner/repo
		noProto := strings.TrimPrefix(strings.TrimPrefix(clean, "https://"), "http://")
		slashIdx := strings.Index(noProto, "/")
		if slashIdx != -1 {
			slug = strings.TrimPrefix(noProto[slashIdx:], "/")
		} else {
			slug = noProto
		}
		return webURL, slug
	}

	if strings.HasPrefix(clean, "ssh://git@") {
		noProto := strings.TrimPrefix(clean, "ssh://git@")
		slashIdx := strings.Index(noProto, "/")
		if slashIdx != -1 {
			host := noProto[:slashIdx]
			path := strings.TrimPrefix(noProto[slashIdx:], "/")
			webURL = fmt.Sprintf("https://%s/%s", host, path)
			slug = path
			return webURL, slug
		}
	}

	return clean, clean
}

func terminalHyperlink(url, text string) string {
	if url == "" {
		return text
	}
	// OSC 8 ; ; url ST text OSC 8 ; ; ST
	return fmt.Sprintf("\x1b]8;;%s\x1b\\%s\x1b]8;;\x1b\\", url, text)
}

type itemToScan struct {
	parentDir string
	fullPath  string
}

type batchScanMsg struct {
	items []itemToScan
}

func startScanWorker(targetDirs []string) tea.Cmd {
	return func() tea.Msg {
		var items []itemToScan
		for _, target := range targetDirs {
			expanded := expandHome(target)
			entries, err := os.ReadDir(expanded)
			if err != nil {
				continue
			}

			parentName := filepath.Base(expanded)
			for _, entry := range entries {
				if entry.IsDir() {
					items = append(items, itemToScan{
						parentDir: parentName,
						fullPath:  filepath.Join(expanded, entry.Name()),
					})
				}
			}
		}

		return batchScanMsg{items: items}
	}
}

type allScannedMsg struct {
	results []RepoStatus
}

func executeAllScans(items []itemToScan) tea.Cmd {
	return func() tea.Msg {
		results := make([]RepoStatus, len(items))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8) // Limit concurrency to avoid file descriptor or CPU spikes

		for i, it := range items {
			wg.Add(1)
			go func(idx int, pDir, fPath string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				results[idx] = inspectRepo(fPath, pDir)
			}(i, it.parentDir, it.fullPath)
		}

		wg.Wait()
		return allScannedMsg{results: results}
	}
}

func (m model) filteredRepos() []RepoStatus {
	var filtered []RepoStatus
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

	groups := m.groupedRepos(filtered)
	var flattened []RepoStatus
	for _, g := range groups {
		flattened = append(flattened, g.Repos...)
	}
	return flattened
}

func (m model) groupedRepos(repos []RepoStatus) []RepoGroup {
	if len(repos) == 0 {
		return nil
	}

	switch m.groupMode {
	case GroupStatus:
		var dirty, clean, nonGit []RepoStatus
		for _, r := range repos {
			if !r.IsGit {
				nonGit = append(nonGit, r)
			} else if r.IsClean {
				clean = append(clean, r)
			} else {
				dirty = append(dirty, r)
			}
		}
		var res []RepoGroup
		if len(dirty) > 0 {
			res = append(res, RepoGroup{Title: fmt.Sprintf("󰅚 DIRTY (%d)", len(dirty)), Repos: dirty})
		}
		if len(clean) > 0 {
			res = append(res, RepoGroup{Title: fmt.Sprintf(" CLEAN (%d)", len(clean)), Repos: clean})
		}
		if len(nonGit) > 0 {
			res = append(res, RepoGroup{Title: fmt.Sprintf("󰅙 NON-GIT (%d)", len(nonGit)), Repos: nonGit})
		}
		return res

	case GroupDirectory:
		groupsMap := make(map[string][]RepoStatus)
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
		var res []RepoGroup
		for _, p := range order {
			list := groupsMap[p]
			res = append(res, RepoGroup{Title: fmt.Sprintf("󰉋 %s (%d)", strings.ToUpper(p), len(list)), Repos: list})
		}
		return res

	default: // GroupNone
		return []RepoGroup{{Title: "", Repos: repos}}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
			visible := len(m.filteredRepos())
			if m.cursor < visible-1 {
				m.cursor++
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("up", "k"))):
			cols := m.gridCols()
			if m.cursor-cols >= 0 {
				m.cursor -= cols
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("down", "j"))):
			cols := m.gridCols()
			visible := len(m.filteredRepos())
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
			// Cycle filter: all -> dirty -> clean -> non-git -> all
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
			visible := len(m.filteredRepos())
			if visible > 0 {
				m.cursor = visible - 1
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("+", "="))):
			current := m.gridCols()
			if current < 12 {
				m.userCols = current + 1
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("-", "_"))):
			current := m.gridCols()
			if current > 1 {
				m.userCols = current - 1
				m.ensureVisible()
			}

		case key.Matches(msg, key.NewBinding(key.WithKeys("]"))):
			// Cycle grouping forward: None -> Status -> Directory -> None
			m.groupMode = (m.groupMode + 1) % 3
			m.cursor = 0
			m.ensureVisible()

		case key.Matches(msg, key.NewBinding(key.WithKeys("["))):
			// Cycle grouping backward
			m.groupMode = (m.groupMode + 2) % 3
			m.cursor = 0
			m.ensureVisible()

		case key.Matches(msg, key.NewBinding(key.WithKeys("g"))):
			// Open lazygit in selected repo
			repos := m.filteredRepos()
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
			// Open path in configured terminal ($TERMINAL or default shell)
			repos := m.filteredRepos()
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
				// Fallback: spawn user shell in directory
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
			// Open remote origin in browser via xdg-open
			repos := m.filteredRepos()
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
		// Trigger a quick rescan after returning from lazygit/terminal to update status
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

		// Keep ticking if scanning or if any GitHub stats are still loading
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

		// If gh CLI is present, fire async fetch commands for GitHub repos
		if _, err := exec.LookPath("gh"); err == nil {
			for _, r := range m.repos {
				if r.IsGitHub && r.RemoteSlug != "" {
					cmds = append(cmds, fetchGHStats(r.DirPath, r.RemoteSlug))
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

func (m model) gridCols() int {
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

func (m *model) ensureVisible() {
	if !m.ready {
		return
	}
	m.updateViewportContent()

	cols := m.gridCols()
	if cols <= 0 {
		cols = 1
	}

	// Calculate target Y position taking group section headers into account
	targetY := 0
	groups := m.getVisibleGroups()
	currentIndex := 0
	found := false

	for _, g := range groups {
		if g.Title != "" {
			targetY += 2 // header height (title + separator/spacing)
		}
		groupRows := (len(g.Repos) + cols - 1) / cols
		if m.cursor >= currentIndex && m.cursor < currentIndex+len(g.Repos) {
			rowInGroup := (m.cursor - currentIndex) / cols
			targetY += rowInGroup * 7 // card height 5 + 1 margin + 1 spacing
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

func (m model) getVisibleGroups() []RepoGroup {
	var filtered []RepoStatus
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
	return m.groupedRepos(filtered)
}

func (m *model) updateViewportContent() {
	if !m.ready {
		return
	}
	content := m.renderCards()
	m.viewport.SetContent(content)
}

func (m model) renderCard(r RepoStatus, isSelected bool, width int) string {
	borderColor := lipgloss.Color("238")
	if isSelected {
		borderColor = lipgloss.Color("39")
	}

	cleanColor := lipgloss.Color("82")
	addColor := lipgloss.Color("82")
	delColor := lipgloss.Color("196")
	untrackedColor := lipgloss.Color("214")
	remoteColor := lipgloss.Color("245")
	noRemoteColor := lipgloss.Color("208")
	nonGitColor := lipgloss.Color("240")

	cardBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(0, 1).
		MarginRight(1).
		MarginBottom(1).
		Width(width).
		Height(5)
	var title string
	if isSelected {
		title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("󰉋 " + truncate(r.DisplayName, width-4))
	} else {
		title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252")).Render("󰉋 " + truncate(r.DisplayName, width-4))
	}

	var statusLine string
	var detailsLine string

	if !r.IsGit {
		statusLine = lipgloss.NewStyle().Foreground(nonGitColor).Render("󰅙 Not a git repository")
		detailsLine = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("──")
	} else if r.IsClean {
		statusLine = lipgloss.NewStyle().Foreground(cleanColor).Render(" Clean")
		if r.HasRemote {
			label := r.RemoteSlug
			if label == "" {
				label = r.RemoteURL
			}
			linked := terminalHyperlink(r.RemoteWebURL, truncate(label, width-4))
			detailsLine = lipgloss.NewStyle().Foreground(remoteColor).Render("󰊢 " + linked)
		} else {
			detailsLine = lipgloss.NewStyle().Foreground(noRemoteColor).Render("󰞋 No remote origin")
		}
	} else {
		addStr := lipgloss.NewStyle().Foreground(addColor).Render(fmt.Sprintf("+%d", r.Additions))
		delStr := lipgloss.NewStyle().Foreground(delColor).Render(fmt.Sprintf("-%d", r.Deletions))
		uncommittedIcon := lipgloss.NewStyle().Foreground(delColor).Render("󰅚")
		statusLine = fmt.Sprintf("%s %s/%s", uncommittedIcon, addStr, delStr)
		if r.UntrackedCount > 0 {
			statusLine += " " + lipgloss.NewStyle().Foreground(untrackedColor).Render(fmt.Sprintf("(%d untracked)", r.UntrackedCount))
		}
		if r.HasRemote {
			label := r.RemoteSlug
			if label == "" {
				label = r.RemoteURL
			}
			linked := terminalHyperlink(r.RemoteWebURL, truncate(label, width-4))
			detailsLine = lipgloss.NewStyle().Foreground(remoteColor).Render("󰊢 " + linked)
		} else {
			detailsLine = lipgloss.NewStyle().Foreground(noRemoteColor).Render("󰞋 No remote origin")
		}
	}

	var ghLine string
	if r.IsGitHub {
		if r.GHLoading {
			ghLine = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(fmt.Sprintf("%s fetching gh stats...", m.spinner.View()))
		} else if r.GHLoaded {
			issueStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
			prStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
			ghLine = fmt.Sprintf("%s  %s",
				issueStyle.Render(fmt.Sprintf(" %d", r.OpenIssues)),
				prStyle.Render(fmt.Sprintf(" %d", r.OpenPRs)),
			)
		}
	}

	var cardContent string
	if ghLine != "" {
		cardContent = fmt.Sprintf("%s\n%s\n%s\n%s", title, statusLine, detailsLine, ghLine)
	} else {
		cardContent = fmt.Sprintf("%s\n%s\n%s", title, statusLine, detailsLine)
	}
	return cardBox.Render(cardContent)
}

func truncate(s string, maxLen int) string {
	if maxLen <= 3 {
		return s
	}
	if len(s) > maxLen {
		return s[:maxLen-3] + "..."
	}
	return s
}

func (m model) renderCards() string {
	groups := m.getVisibleGroups()
	if len(groups) == 0 {
		if m.scanning {
			return lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Padding(1, 2).Render("Scanning repositories...")
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Padding(1, 2).Render("No matching repositories found.")
	}

	cols := m.gridCols()
	cardW := 36
	if m.width > 0 {
		available := m.width - 2
		calculatedW := (available / cols) - 3
		if calculatedW >= 32 {
			cardW = calculatedW
		}
	}

	sectionTitleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("221")).
		MarginTop(1)

	var sectionBlocks []string
	globalIdx := 0

	for _, g := range groups {
		var renderedCards []string
		for _, r := range g.Repos {
			renderedCards = append(renderedCards, m.renderCard(r, globalIdx == m.cursor, cardW))
			globalIdx++
		}

		var rows []string
		for i := 0; i < len(renderedCards); i += cols {
			end := i + cols
			if end > len(renderedCards) {
				end = len(renderedCards)
			}
			row := lipgloss.JoinHorizontal(lipgloss.Top, renderedCards[i:end]...)
			rows = append(rows, row)
		}

		groupCardsBlock := lipgloss.JoinVertical(lipgloss.Left, rows...)
		if g.Title != "" {
			header := sectionTitleStyle.Render(g.Title)
			sectionBlocks = append(sectionBlocks, fmt.Sprintf("%s\n%s", header, groupCardsBlock))
		} else {
			sectionBlocks = append(sectionBlocks, groupCardsBlock)
		}
	}

	return lipgloss.JoinVertical(lipgloss.Left, sectionBlocks...)
}

func (m model) View() string {
	if !m.ready {
		return "\n  Initializing..."
	}

	// Calculate counts
	var dirtyCount, cleanCount, nonGitCount int
	for _, r := range m.repos {
		if !r.IsGit {
			nonGitCount++
		} else if r.IsClean {
			cleanCount++
		} else {
			dirtyCount++
		}
	}

	// Header
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("230")).
		Background(lipgloss.Color("62")).
		Padding(0, 1)

	statusText := ""
	if m.scanning {
		statusText = fmt.Sprintf(" %s Scanning directories...", m.spinner.View())
	} else {
		statusText = fmt.Sprintf(" Total: %d  Dirty: %d  Clean: %d  Non-git: %d",
			len(m.repos), dirtyCount, cleanCount, nonGitCount)
	}

	filterBadge := lipgloss.NewStyle().
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("238")).
		Padding(0, 1).
		Render(fmt.Sprintf("Filter: %s (Tab/f)", strings.ToUpper(m.filter)))

	groupBadge := lipgloss.NewStyle().
		Foreground(lipgloss.Color("222")).
		Background(lipgloss.Color("237")).
		Padding(0, 1).
		Render(fmt.Sprintf("Group: %s ([/])", m.groupMode.String()))

	headerLine1 := fmt.Sprintf("%s%s  %s  %s", titleStyle.Render("otter"), statusText, filterBadge, groupBadge)
	if m.actionMsg != "" {
		msgBadge := lipgloss.NewStyle().
			Foreground(lipgloss.Color("208")).
			Bold(true).
			Padding(0, 1).
			Render(m.actionMsg)
		headerLine1 += "  " + msgBadge
	}
	separator := lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render(strings.Repeat("─", max(20, m.width)))

	header := fmt.Sprintf("%s\n%s\n", headerLine1, separator)

	// Footer / Help
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	help := helpStyle.Render("g: Lazygit • t: Terminal • o: Open Remote • +/-: Cols • [/]: Group • Tab/f: Filter • q: Quit")
	return fmt.Sprintf("%s%s\n%s", header, m.viewport.View(), help)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func main() {
	targetDirs := []string{
		"~/Projects",
		"~/Deck",
	}

	// Allow custom arguments if provided
	if len(os.Args) > 1 {
		targetDirs = os.Args[1:]
	}

	p := tea.NewProgram(
		initialModel(targetDirs),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running program: %v\n", err)
		os.Exit(1)
	}
}
