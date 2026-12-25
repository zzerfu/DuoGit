package github

import (
	"context"
	"errors"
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
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	Homepage      string `json:"homepage"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	Archived      bool   `json:"archived"`
	CloneURL      string `json:"clone_url"`
	SSHURL        string `json:"ssh_url"`
	HTMLURL       string `json:"html_url"`
	Size          int64  `json:"size"`
	PushedAt      string `json:"pushed_at"`
	UpdatedAt     string `json:"updated_at"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
}

type apiBranch struct {
	Name   string `json:"name"`
	Commit struct {
		SHA string `json:"sha"`
	} `json:"commit"`
}

// GetUser validates the PAT and returns normalized account status including OAuth scopes.
func (c *Client) GetUser(ctx context.Context) (domain.AccountStatus, error) {
	status := domain.AccountStatus{
		Platform:   domain.PlatformGitHub,
		Configured: c.token != "",
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if c.token == "" {
		return status, domain.ErrNotConfigured
	}

	start := time.Now()
	var u apiUser
	headers, err := c.doJSON(ctx, http.MethodGet, c.baseURL+"/user", &u)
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

	rawScopes := strings.TrimSpace(headers.Get("X-OAuth-Scopes"))
	if rawScopes != "" {
		for _, s := range strings.Split(rawScopes, ",") {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				status.Scopes = append(status.Scopes, trimmed)
			}
		}
	} else {
		status.ScopeNote = "未返回 X-OAuth-Scopes（Fine-grained PAT 请确认已按仓库授予 Contents 只读权限）"
	}
	return status, nil
}

// ListRepos fetches all repositories owned by the authenticated user following Link pagination.
func (c *Client) ListRepos(ctx context.Context) ([]domain.Repo, error) {
	nextURL := c.baseURL + "/user/repos?affiliation=owner&per_page=100&sort=pushed"
	var out []domain.Repo

	for nextURL != "" {
		var page []apiRepo
		headers, err := c.doJSON(ctx, http.MethodGet, nextURL, &page)
		if err != nil {
			return nil, err
		}
		for _, r := range page {
			cloneURL := strings.TrimSpace(r.CloneURL)
			sshURL := strings.TrimSpace(r.SSHURL)
			if cloneURL == "" && r.Owner.Login != "" && r.Name != "" {
				cloneURL = "https://github.com/" + r.Owner.Login + "/" + r.Name + ".git"
			}
			if sshURL == "" && r.Owner.Login != "" && r.Name != "" {
				sshURL = "git@github.com:" + r.Owner.Login + "/" + r.Name + ".git"
			}
			out = append(out, domain.Repo{
				ID:            r.ID,
				Platform:      domain.PlatformGitHub,
				Owner:         r.Owner.Login,
				Name:          r.Name,
				Path:          r.Name,
				FullName:      r.FullName,
				Description:   r.Description,
				Homepage:      r.Homepage,
				DefaultBranch: r.DefaultBranch,
				Private:       r.Private,
				Archived:      r.Archived,
				Empty:         r.Size == 0 && r.PushedAt == "",
				CloneURL:      cloneURL,
				SSHURL:        sshURL,
				HTMLURL:       r.HTMLURL,
				SizeKB:        r.Size,
				PushedAt:      r.PushedAt,
				UpdatedAt:     r.UpdatedAt,
			})
		}
		nextURL = parseNextLink(headers.Get("Link"))
	}
	return out, nil
}

// GetBranchHead returns the latest commit SHA for the given branch.
// Empty or missing branches return ("", nil).
func (c *Client) GetBranchHead(ctx context.Context, owner, repo, branch string) (string, error) {
	if owner == "" || repo == "" || branch == "" {
		return "", nil
	}
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/branches/" + url.PathEscape(branch)
	var b apiBranch
	_, err := c.doJSON(ctx, http.MethodGet, endpoint, &b)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", nil
		}
		var appErr *domain.AppError
		if errors.As(err, &appErr) && appErr.StatusCode == http.StatusConflict {
			return "", nil
		}
		return "", err
	}
	return b.Commit.SHA, nil
}
