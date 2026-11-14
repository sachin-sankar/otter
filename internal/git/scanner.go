package git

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

	"github.com/sachin-sankar/otter/internal/model"
)

// ItemToScan represents a discovered path to inspect.
type ItemToScan struct {
	ParentDir string
	FullPath  string
}

// ExpandHome expands tilde (~) and environment variables in file paths.
func ExpandHome(path string) string {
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

// DiscoverDirectories walks the provided top-level target directories and returns their subdirectories.
func DiscoverDirectories(targetDirs []string) []ItemToScan {
	var items []ItemToScan
	for _, target := range targetDirs {
		expanded := ExpandHome(target)
		entries, err := os.ReadDir(expanded)
		if err != nil {
			continue
		}

		parentName := filepath.Base(expanded)
		for _, entry := range entries {
			if entry.IsDir() {
				items = append(items, ItemToScan{
					ParentDir: parentName,
					FullPath:  filepath.Join(expanded, entry.Name()),
				})
			}
		}
	}
	return items
}

// InspectRepo evaluates git repository state, diffs, untracked files, and remote endpoints.
func InspectRepo(fullPath string, parentDir string) model.RepoStatus {
	displayName := fmt.Sprintf("%s/%s", parentDir, filepath.Base(fullPath))
	res := model.RepoStatus{
		DirPath:     fullPath,
		DisplayName: displayName,
		ParentDir:   parentDir,
	}

	gitDir := filepath.Join(fullPath, ".git")
	if info, err := os.Stat(gitDir); err != nil || (!info.IsDir() && !strings.HasSuffix(info.Name(), ".git")) {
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
			res.RemoteWebURL, res.RemoteSlug = ParseRemoteInfo(remote)
			if strings.Contains(strings.ToLower(res.RemoteWebURL), "github.com") {
				res.IsGitHub = true
				res.GHLoading = true
			}
		}
	}

	return res
}

// ScanAllConcurrent runs InspectRepo on all discovered directories concurrently with bounded concurrency.
func ScanAllConcurrent(items []ItemToScan, concurrencyLimit int) []model.RepoStatus {
	if concurrencyLimit <= 0 {
		concurrencyLimit = 8
	}
	results := make([]model.RepoStatus, len(items))
	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrencyLimit)

	for i, it := range items {
		wg.Add(1)
		go func(idx int, pDir, fPath string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = InspectRepo(fPath, pDir)
		}(i, it.ParentDir, it.FullPath)
	}

	wg.Wait()
	return results
}

// ParseRemoteInfo extracts browser URL and owner/repo slug from git remotes.
func ParseRemoteInfo(rawURL string) (webURL string, slug string) {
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

// FetchGitHubStats queries open issues and pull requests count via gh CLI GraphQL API.
func FetchGitHubStats(slug string) (issues int, prs int, ok bool) {
	parts := strings.Split(slug, "/")
	if len(parts) != 2 {
		return 0, 0, false
	}
	owner, name := parts[0], parts[1]
	query := `query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { issues(states: OPEN) { totalCount } pullRequests(states: OPEN) { totalCount } } }`
	cmd := exec.Command("gh", "api", "graphql", "-F", "owner="+owner, "-F", "name="+name, "-f", "query="+query)
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, false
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
		return 0, 0, false
	}

	return resp.Data.Repository.Issues.TotalCount, resp.Data.Repository.PullRequests.TotalCount, true
}
