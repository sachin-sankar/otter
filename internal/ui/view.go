package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/sachin-sankar/otter/internal/model"
)

// RenderCards renders all visible repository groups into formatted card rows.
func RenderCards(groups []model.RepoGroup, cursor int, width int, cols int, scanning bool, spinnerView string) string {
	if len(groups) == 0 {
		if scanning {
			return lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Padding(1, 2).Render("Scanning repositories...")
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Padding(1, 2).Render("No matching repositories found.")
	}

	cardW := 36
	if width > 0 {
		available := width - 2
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
			renderedCards = append(renderedCards, RenderCard(r, globalIdx == cursor, cardW, spinnerView))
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

// RenderHeader renders the top title, counts, filters, and grouping badges.
func RenderHeader(repos []model.RepoStatus, scanning bool, spinnerView string, filter string, groupMode model.GroupingMode, actionMsg string, width int) string {
	var dirtyCount, cleanCount, nonGitCount int
	for _, r := range repos {
		if !r.IsGit {
			nonGitCount++
		} else if r.IsClean {
			cleanCount++
		} else {
			dirtyCount++
		}
	}

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("230")).
		Background(lipgloss.Color("62")).
		Padding(0, 1)

	statusText := ""
	if scanning {
		statusText = fmt.Sprintf(" %s Scanning directories...", spinnerView)
	} else {
		statusText = fmt.Sprintf(" Total: %d  Dirty: %d  Clean: %d  Non-git: %d",
			len(repos), dirtyCount, cleanCount, nonGitCount)
	}

	filterBadge := lipgloss.NewStyle().
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("238")).
		Padding(0, 1).
		Render(fmt.Sprintf("Filter: %s (Tab/f)", strings.ToUpper(filter)))

	groupBadge := lipgloss.NewStyle().
		Foreground(lipgloss.Color("222")).
		Background(lipgloss.Color("237")).
		Padding(0, 1).
		Render(fmt.Sprintf("Group: %s ([/])", groupMode.String()))

	headerLine1 := fmt.Sprintf("%s%s  %s  %s", titleStyle.Render("otter"), statusText, filterBadge, groupBadge)
	if actionMsg != "" {
		msgBadge := lipgloss.NewStyle().
			Foreground(lipgloss.Color("208")).
			Bold(true).
			Padding(0, 1).
			Render(actionMsg)
		headerLine1 += "  " + msgBadge
	}

	w := width
	if w < 20 {
		w = 20
	}
	separator := lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render(strings.Repeat("─", w))

	return fmt.Sprintf("%s\n%s\n", headerLine1, separator)
}

// RenderFooter renders the bottom keybindings help bar.
func RenderFooter() string {
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	return helpStyle.Render("g: Lazygit • t: Terminal • o: Open Remote • +/-: Cols • [/]: Group • Tab/f: Filter • q: Quit")
}
