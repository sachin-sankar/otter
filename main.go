package main

import (
	"bufio"
	"bytes"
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
	HasRemote      bool
	Err            error
}

type scanStartedMsg struct {
	Total int
}

type repoScannedMsg struct {
	Index  int
	Status RepoStatus
}

type scanCompleteMsg struct{}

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
		}
	}

	return res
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
	if m.filter == "all" {
		return m.repos
	}
	var res []RepoStatus
	for _, r := range m.repos {
		switch m.filter {
		case "dirty":
			if r.IsGit && !r.IsClean {
				res = append(res, r)
			}
		case "clean":
			if r.IsGit && r.IsClean {
				res = append(res, r)
			}
		case "non-git":
			if !r.IsGit {
				res = append(res, r)
			}
		}
	}
	return res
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

		case key.Matches(msg, key.NewBinding(key.WithKeys("home", "g"))):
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
		}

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
		if m.scanning {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}

	case batchScanMsg:
		m.totalCount = len(msg.items)
		cmds = append(cmds, executeAllScans(msg.items))

	case allScannedMsg:
		m.repos = msg.results
		m.scanning = false
		m.cursor = 0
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
	rowIndex := m.cursor / cols
	// Each card row is 6 lines tall
	rowHeight := 6
	targetY := rowIndex * rowHeight

	if targetY < m.viewport.YOffset {
		m.viewport.SetYOffset(targetY)
	} else if targetY+rowHeight > m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(targetY + rowHeight - m.viewport.Height)
	}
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
		Height(4)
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
			detailsLine = lipgloss.NewStyle().Foreground(remoteColor).Render("󰊢 " + truncate(r.RemoteURL, width-4))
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
			detailsLine = lipgloss.NewStyle().Foreground(remoteColor).Render("󰊢 " + truncate(r.RemoteURL, width-4))
		} else {
			detailsLine = lipgloss.NewStyle().Foreground(noRemoteColor).Render("󰞋 No remote origin")
		}
	}

	cardContent := fmt.Sprintf("%s\n%s\n%s", title, statusLine, detailsLine)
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
	repos := m.filteredRepos()
	if len(repos) == 0 {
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

	var renderedCards []string
	for i, r := range repos {
		renderedCards = append(renderedCards, m.renderCard(r, i == m.cursor, cardW))
	}

	// Group cards into rows
	var rows []string
	for i := 0; i < len(renderedCards); i += cols {
		end := i + cols
		if end > len(renderedCards) {
			end = len(renderedCards)
		}
		row := lipgloss.JoinHorizontal(lipgloss.Top, renderedCards[i:end]...)
		rows = append(rows, row)
	}

	return lipgloss.JoinVertical(lipgloss.Left, rows...)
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

	headerLine1 := fmt.Sprintf("%s%s  %s", titleStyle.Render("otter"), statusText, filterBadge)
	separator := lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render(strings.Repeat("─", max(20, m.width)))

	header := fmt.Sprintf("%s\n%s\n", headerLine1, separator)

	// Footer / Help
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	help := helpStyle.Render("Arrows / hjkl: Navigate • +/-: Columns • Tab/f: Filter • r: Refresh • q: Quit")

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
