package gitee

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"duogit/internal/domain"
)

type apiUser struct {
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

type apiRepo struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	Homepage      string `json:"homepage"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	Empty         bool   `json:"empty"`
	CloneURL      string `json:"clone_url"`
	SSHURL        string `json:"ssh_url"`
	HTMLURL       string `json:"html_url"`
	PushedAt      string `json:"pushed_at"`
	UpdatedAt     string `json:"updated_at"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
	Namespace struct {
		Path string `json:"path"`
	} `json:"namespace"`
}

type apiBranch struct {
	Name   string `json:"name"`
	Commit struct {
		SHA string `json:"sha"`
	} `json:"commit"`
}

// CreateRepoRequest defines parameters for creating a Gitee user repository.
type CreateRepoRequest struct {
	Name        string `json:"name"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	Private     bool   `json:"private"`
	AutoInit    bool   `json:"auto_init"`
}

// UpdateRepoRequest defines parameters for updating Gitee repository metadata.
// Note: Gitee PATCH /repos/{owner}/{repo} expects name to be included.
type UpdateRepoRequest struct {
	Name        string `json:"name"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description"`
	Homepage    string `json:"homepage,omitempty"`
	Private     bool   `json:"private"`
}

// GetUser validates the Gitee Private Token and returns normalized account status.
func (c *Client) GetUser(ctx context.Context) (domain.AccountStatus, error) {
	status := domain.AccountStatus{
		Platform:   domain.PlatformGitee,
		Configured: c.token != "",
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if c.token == "" {
		return status, domain.ErrNotConfigured
	}

	start := time.Now()
	var u apiUser
	_, err := c.doJSON(ctx, http.MethodGet, c.baseURL+"/user", nil, &u)
	status.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		status.Error = err.Error()
		status.ErrorHint = domain.UserHintOf(err)
		return status, err
	}

	status.Connected = true
	status.Username = u.Login
	status.Name = u.Name
	status.AvatarURL = u.AvatarURL
	status.ScopeNote = "请确保令牌包含 projects 与 user_info 权限"
	return status, nil
}

// ListRepos fetches all personal repositories on Gitee using total_page header pagination
// with a len(page) < perPage fallback termination check.
func (c *Client) ListRepos(ctx context.Context) ([]domain.Repo, error) {
	const perPage = 100
	var out []domain.Repo

	for pageNum := 1; ; pageNum++ {
		endpoint := fmt.Sprintf("%s/user/repos?type=personal&per_page=%d&page=%d&sort=pushed", c.baseURL, perPage, pageNum)
		var page []apiRepo
		headers, err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &page)
		if err != nil {
			return nil, err
		}
		for _, r := range page {
			out = append(out, normalizeRepo(r))
		}
		totalPage := parseTotalPage(headers)
		if totalPage > 0 {
			if pageNum >= totalPage || len(page) == 0 {
				break
			}
			continue
		}
		if len(page) < perPage {
			break
		}
	}
	return out, nil
}

// GetBranchHead returns the latest commit SHA for the given branch on Gitee.
// Missing/empty branches return ("", nil).
func (c *Client) GetBranchHead(ctx context.Context, owner, repo, branch string) (string, error) {
	if owner == "" || repo == "" || branch == "" {
		return "", nil
	}
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/branches/" + url.PathEscape(branch)
	var b apiBranch
	_, err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &b)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", nil
		}
		return "", err
	}
	return b.Commit.SHA, nil
}

// GetRepo fetches a single repository record from Gitee.
func (c *Client) GetRepo(ctx context.Context, owner, repo string) (domain.Repo, error) {
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	var r apiRepo
	if _, err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &r); err != nil {
		return domain.Repo{}, err
	}
	return normalizeRepo(r), nil
}

// CreateRepo creates a new personal repository on Gitee.
func (c *Client) CreateRepo(ctx context.Context, req CreateRepoRequest) (domain.Repo, error) {
	if strings.TrimSpace(req.Name) == "" {
		return domain.Repo{}, domain.NewAppError("gitee_invalid_repo", "仓库名称不能为空", "请提供有效的仓库名称。", 0, domain.ErrValidationFailed)
	}
	if strings.TrimSpace(req.Path) == "" {
		req.Path = req.Name
	}
	var created apiRepo
	_, err := c.doJSON(ctx, http.MethodPost, c.baseURL+"/user/repos", req, &created)
	if err != nil {
		return domain.Repo{}, err
	}
	return normalizeRepo(created), nil
}

// UpdateRepo updates repository metadata (description/homepage/private) on Gitee.
func (c *Client) UpdateRepo(ctx context.Context, owner, repo string, req UpdateRepoRequest) (domain.Repo, error) {
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	var updated apiRepo
	_, err := c.doJSON(ctx, http.MethodPatch, endpoint, req, &updated)
	if err != nil {
		return domain.Repo{}, err
	}
	return normalizeRepo(updated), nil
}

func normalizeRepo(r apiRepo) domain.Repo {
	owner := r.Namespace.Path
	if owner == "" {
		owner = r.Owner.Login
	}
	path := r.Path
	if path == "" {
		path = r.Name
	}
	fullName := r.FullName
	if fullName == "" && owner != "" {
		fullName = owner + "/" + path
	}

	// Real Gitee API v5 responses often omit clone_url and return the .git URL in html_url.
	cloneURL := strings.TrimSpace(r.CloneURL)
	htmlURL := strings.TrimSpace(r.HTMLURL)
	sshURL := strings.TrimSpace(r.SSHURL)

	if cloneURL == "" {
		if strings.HasPrefix(htmlURL, "http://") || strings.HasPrefix(htmlURL, "https://") {
			if strings.HasSuffix(strings.ToLower(htmlURL), ".git") {
				cloneURL = htmlURL
			} else {
				cloneURL = strings.TrimRight(htmlURL, "/") + ".git"
			}
		} else if owner != "" && path != "" {
			cloneURL = fmt.Sprintf("https://gitee.com/%s/%s.git", owner, path)
		}
	}
	if sshURL == "" && owner != "" && path != "" {
		sshURL = fmt.Sprintf("git@gitee.com:%s/%s.git", owner, path)
	}
	if htmlURL == "" && owner != "" && path != "" {
		htmlURL = fmt.Sprintf("https://gitee.com/%s/%s", owner, path)
	} else {
		htmlURL = strings.TrimSuffix(htmlURL, ".git")
	}

	return domain.Repo{
		ID:            r.ID,
		Platform:      domain.PlatformGitee,
		Owner:         owner,
		Name:          r.Name,
		Path:          path,
		FullName:      fullName,
		Description:   r.Description,
		Homepage:      r.Homepage,
		DefaultBranch: r.DefaultBranch,
		Private:       r.Private,
		Empty:         r.Empty || r.PushedAt == "",
		CloneURL:      cloneURL,
		SSHURL:        sshURL,
		HTMLURL:       htmlURL,
		PushedAt:      r.PushedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}
