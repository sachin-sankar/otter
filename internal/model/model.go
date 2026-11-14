package model

// GroupingMode defines how repository cards are organized.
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

// RepoStatus holds information about a local directory and its git state.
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

// RepoGroup represents a categorized section of repositories.
type RepoGroup struct {
	Title string
	Repos []RepoStatus
}
