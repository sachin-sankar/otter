package ui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/sachin-sankar/otter/internal/model"
)

// Truncate caps a string to maxLen with an ellipsis if exceeded.
func Truncate(s string, maxLen int) string {
	if maxLen <= 3 {
		return s
	}
	if len(s) > maxLen {
		return s[:maxLen-3] + "..."
	}
	return s
}

// TerminalHyperlink wraps text in an OSC 8 terminal hyperlink escape code.
func TerminalHyperlink(url, text string) string {
	if url == "" {
		return text
	}
	return fmt.Sprintf("\x1b]8;;%s\x1b\\%s\x1b]8;;\x1b\\", url, text)
}

// RenderCard renders a single repository card.
func RenderCard(r model.RepoStatus, isSelected bool, width int, spinnerView string) string {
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
		title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("󰉋 " + Truncate(r.DisplayName, width-4))
	} else {
		title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252")).Render("󰉋 " + Truncate(r.DisplayName, width-4))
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
			linked := TerminalHyperlink(r.RemoteWebURL, Truncate(label, width-4))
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
			linked := TerminalHyperlink(r.RemoteWebURL, Truncate(label, width-4))
			detailsLine = lipgloss.NewStyle().Foreground(remoteColor).Render("󰊢 " + linked)
		} else {
			detailsLine = lipgloss.NewStyle().Foreground(noRemoteColor).Render("󰞋 No remote origin")
		}
	}

	var ghLine string
	if r.IsGitHub {
		if r.GHLoading {
			ghLine = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(fmt.Sprintf("%s fetching gh stats...", spinnerView))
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
