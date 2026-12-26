package domain

import (
	"sort"
	"strings"
	"time"
)

// Repo represents a normalized repository record from GitHub or Gitee.
type Repo struct {
	ID            int64    `json:"id"`
	Platform      Platform `json:"platform"`
	Owner         string   `json:"owner"`
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	FullName      string   `json:"fullName"`
	Description   string   `json:"description"`
	Homepage      string   `json:"homepage"`
	DefaultBranch string   `json:"defaultBranch"`
	Private       bool     `json:"private"`
	Archived      bool     `json:"archived"`
	Empty         bool     `json:"empty"`
	CloneURL      string   `json:"cloneUrl"`
	SSHURL        string   `json:"sshUrl"`
	HTMLURL       string   `json:"htmlUrl"`
	SizeKB        int64    `json:"sizeKb"`
	HeadSHA       string   `json:"headSha"`
	PushedAt      string   `json:"pushedAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

// SyncStatus classifies the synchronization state of a repository pair.
type SyncStatus string

const (
	StatusGitHubOnly     SyncStatus = "github_only"
	StatusCodeBehind     SyncStatus = "code_behind"
	StatusMissingRelease SyncStatus = "missing_release"
	StatusSynced         SyncStatus = "synced"
	StatusRiskExceeded   SyncStatus = "risk_exceeded"
)

// RepoMapping defines an explicit override mapping a GitHub repository to a Gitee repository.
type RepoMapping struct {
	GitHubFullName string `json:"githubFullName"`
	GiteeOwner     string `json:"giteeOwner"`
	GiteePath      string `json:"giteePath"`
	Disabled       bool   `json:"disabled"`
}

// RepoPair represents a GitHub repository paired with its corresponding Gitee repository (if any).
type RepoPair struct {
	Key          string           `json:"key"`
	GitHub       *Repo            `json:"github,omitempty"`
	Gitee        *Repo            `json:"gitee,omitempty"`
	Mapping      *RepoMapping     `json:"mapping,omitempty"`
	Excluded     bool             `json:"excluded"`
	Status       SyncStatus       `json:"status"`
	Statuses     []SyncStatus     `json:"statuses"`
	DetailLoaded bool             `json:"detailLoaded"`
	CodeBehind   bool             `json:"codeBehind"`
	ReleaseDiff  *ReleaseDiff     `json:"releaseDiff,omitempty"`
	Preflight    *PreflightReport `json:"preflight,omitempty"`
	LastSyncedAt string           `json:"lastSyncedAt,omitempty"`
}

// PairRepos matches GitHub repositories to Gitee repositories with priority:
// 1. Active custom RepoMapping (owner/path if owner specified, else path)
// 2. Exact gitee.Path == gh.Name (or gh.Path) or gitee.Name == gh.Name
// 3. Case-insensitive Path/Name fallback
// Each Gitee repository can be claimed at most once.
func PairRepos(ghRepos, giteeRepos []Repo, mappings []RepoMapping) []RepoPair {
	mappingByGH := make(map[string]RepoMapping, len(mappings))
	for _, m := range mappings {
		if m.Disabled || strings.TrimSpace(m.GitHubFullName) == "" {
			continue
		}
		mappingByGH[strings.ToLower(strings.TrimSpace(m.GitHubFullName))] = m
	}

	claimed := make(map[int]bool, len(giteeRepos))
	pairs := make([]RepoPair, len(ghRepos))

	// Initialize pairs with copies of GitHub repos and attach mappings.
	for i := range ghRepos {
		gh := ghRepos[i]
		key := gh.FullName
		if key == "" {
			key = gh.Owner + "/" + gh.Name
		}
		pair := RepoPair{
			Key:    key,
			GitHub: &gh,
		}
		if m, ok := mappingByGH[strings.ToLower(key)]; ok {
			mc := m
			pair.Mapping = &mc
		}
		pairs[i] = pair
	}

	// Pass 1: Custom mapping overrides.
	for i := range pairs {
		m := pairs[i].Mapping
		if m == nil {
			continue
		}
		targetOwner := strings.ToLower(strings.TrimSpace(m.GiteeOwner))
		targetPath := strings.ToLower(strings.TrimSpace(m.GiteePath))
		if targetPath == "" {
			continue
		}
		for gi := range giteeRepos {
			if claimed[gi] {
				continue
			}
			g := giteeRepos[gi]
			ownerMatch := targetOwner == "" || strings.ToLower(g.Owner) == targetOwner
			pathMatch := strings.ToLower(g.Path) == targetPath || strings.ToLower(g.Name) == targetPath
			if ownerMatch && pathMatch {
				gc := g
				pairs[i].Gitee = &gc
				claimed[gi] = true
				break
			}
		}
	}

	// Pass 2: Exact match by Path/Name.
	for i := range pairs {
		if pairs[i].Gitee != nil || pairs[i].Mapping != nil {
			continue
		}
		gh := pairs[i].GitHub
		ghSlug := gh.Path
		if ghSlug == "" {
			ghSlug = gh.Name
		}
		for gi := range giteeRepos {
			if claimed[gi] {
				continue
			}
			g := giteeRepos[gi]
			if g.Path == ghSlug || g.Path == gh.Name || g.Name == gh.Name {
				gc := g
				pairs[i].Gitee = &gc
				claimed[gi] = true
				break
			}
		}
	}

	// Pass 3: Case-insensitive fallback match.
	for i := range pairs {
		if pairs[i].Gitee != nil || pairs[i].Mapping != nil {
			continue
		}
		gh := pairs[i].GitHub
		ghSlugLower := strings.ToLower(gh.Path)
		ghNameLower := strings.ToLower(gh.Name)
		if ghSlugLower == "" {
			ghSlugLower = ghNameLower
		}
		for gi := range giteeRepos {
			if claimed[gi] {
				continue
			}
			g := giteeRepos[gi]
			gPathLower := strings.ToLower(g.Path)
			gNameLower := strings.ToLower(g.Name)
			if gPathLower == ghSlugLower || gPathLower == ghNameLower || gNameLower == ghNameLower {
				gc := g
				pairs[i].Gitee = &gc
				claimed[gi] = true
				break
			}
		}
	}

	for i := range pairs {
		ComputeRepoStatus(&pairs[i])
	}

	sort.SliceStable(pairs, func(i, j int) bool {
		ti := parseRFC3339(pairs[i].GitHub.PushedAt)
		tj := parseRFC3339(pairs[j].GitHub.PushedAt)
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return strings.ToLower(pairs[i].Key) < strings.ToLower(pairs[j].Key)
	})

	return pairs
}

// ComputeRepoStatus evaluates CodeBehind, multi-label Statuses, and primary Status priority.
// Primary priority: github_only > risk_exceeded > code_behind > missing_release > synced.
func ComputeRepoStatus(pair *RepoPair) {
	if pair == nil || pair.GitHub == nil {
		return
	}

	hasRisk := pair.Preflight != nil &&
		(pair.Preflight.HasGitRisk || pair.Preflight.HasAssetSizeRisk || pair.Preflight.HasRepoTotalSizeRisk)

	if pair.Gitee == nil {
		pair.CodeBehind = false
		pair.Statuses = []SyncStatus{StatusGitHubOnly}
		if hasRisk {
			pair.Statuses = append(pair.Statuses, StatusRiskExceeded)
		}
		pair.Status = StatusGitHubOnly
		return
	}

	pair.CodeBehind = computeCodeBehind(pair.GitHub, pair.Gitee)
	hasMissingRelease := pair.ReleaseDiff != nil &&
		(pair.ReleaseDiff.MissingReleases > 0 || pair.ReleaseDiff.MissingAssets > 0)

	statuses := make([]SyncStatus, 0, 3)
	if hasRisk {
		statuses = append(statuses, StatusRiskExceeded)
	}
	if pair.CodeBehind {
		statuses = append(statuses, StatusCodeBehind)
	}
	if hasMissingRelease {
		statuses = append(statuses, StatusMissingRelease)
	}
	if len(statuses) == 0 {
		statuses = []SyncStatus{StatusSynced}
	}

	pair.Statuses = statuses
	pair.Status = statuses[0]
}

func computeCodeBehind(gh, gitee *Repo) bool {
	if gh.HeadSHA != "" && gitee.HeadSHA != "" {
		return !strings.EqualFold(gh.HeadSHA, gitee.HeadSHA)
	}
	if gh.Empty {
		return false
	}
	if gitee.Empty {
		return true
	}
	ghTime := parseRFC3339(gh.PushedAt)
	giteeTime := parseRFC3339(gitee.PushedAt)
	if ghTime.IsZero() {
		return false
	}
	if giteeTime.IsZero() {
		return true
	}
	// Allow 2s timestamp drift between platforms.
	return ghTime.After(giteeTime.Add(2 * time.Second))
}

func parseRFC3339(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}
