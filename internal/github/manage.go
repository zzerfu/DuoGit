package github

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"duogit/internal/domain"
)

type apiReadme struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	SHA      string `json:"sha"`
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

type apiContentWriteResponse struct {
	Content struct {
		Path string `json:"path"`
		SHA  string `json:"sha"`
	} `json:"content"`
}

// UpdateRepo updates repository name, About metadata (description/homepage), and visibility on GitHub.
func (c *Client) UpdateRepo(ctx context.Context, owner, repo string, req domain.UpdateRepoInfoRequest) (domain.Repo, error) {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return domain.Repo{}, domain.NewAppError("github_invalid_repo", "仓库路径不能为空", "请检查目标仓库名称。", 0, domain.ErrValidationFailed)
	}
	payload := map[string]any{
		"description": req.Description,
		"homepage":    req.Homepage,
		"private":     req.Private,
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		payload["name"] = name
	}
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	var updated apiRepo
	if _, err := c.doJSONWithBody(ctx, http.MethodPatch, endpoint, payload, &updated); err != nil {
		return domain.Repo{}, err
	}
	return normalizeGitHubRepo(updated), nil
}

// DeleteRepo permanently deletes a repository on GitHub (requires delete_repo scope).
func (c *Client) DeleteRepo(ctx context.Context, owner, repo string) error {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return domain.NewAppError("github_invalid_repo", "仓库路径不能为空", "请检查目标仓库名称。", 0, domain.ErrValidationFailed)
	}
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	if _, err := c.doJSONWithBody(ctx, http.MethodDelete, endpoint, nil, nil); err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return domain.NewAppError("github_delete_forbidden",
				"GitHub 权限不足，无法删除仓库 (403)",
				"请确认 GitHub PAT 已勾选 delete_repo（删除仓库）权限。",
				http.StatusForbidden, domain.ErrForbidden)
		}
		return err
	}
	return nil
}

// GetReadme fetches and decodes the repository README from GitHub.
// Missing READMEs return Exists=false with default Path "README.md" instead of an error.
func (c *Client) GetReadme(ctx context.Context, owner, repo string) (domain.RepoReadme, error) {
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/readme"
	var raw apiReadme
	if _, err := c.doJSON(ctx, http.MethodGet, endpoint, &raw); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.RepoReadme{
				Platform: domain.PlatformGitHub,
				Owner:    owner,
				Repo:     repo,
				Path:     "README.md",
				Exists:   false,
			}, nil
		}
		return domain.RepoReadme{}, err
	}
	content, err := decodeBase64Content(raw.Content, raw.Encoding)
	if err != nil {
		return domain.RepoReadme{}, fmt.Errorf("decode github readme: %w", err)
	}
	path := strings.TrimSpace(raw.Path)
	if path == "" {
		path = "README.md"
	}
	return domain.RepoReadme{
		Platform: domain.PlatformGitHub,
		Owner:    owner,
		Repo:     repo,
		Path:     path,
		SHA:      raw.SHA,
		Content:  content,
		Exists:   true,
	}, nil
}

// UpdateReadme creates or updates the README file on GitHub via the Contents API.
func (c *Client) UpdateReadme(ctx context.Context, owner, repo string, req domain.UpdateReadmeRequest) (domain.RepoReadme, error) {
	path := strings.TrimLeft(strings.TrimSpace(req.Path), "/")
	if path == "" {
		path = "README.md"
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		message = "docs: update " + path
	}

	payload := map[string]any{
		"message": message,
		"content": base64.StdEncoding.EncodeToString([]byte(req.Content)),
	}
	if sha := strings.TrimSpace(req.SHA); sha != "" {
		payload["sha"] = sha
	}
	if branch := strings.TrimSpace(req.Branch); branch != "" {
		payload["branch"] = branch
	}

	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/contents/" + escapePathSegments(path)
	var resp apiContentWriteResponse
	if _, err := c.doJSONWithBody(ctx, http.MethodPut, endpoint, payload, &resp); err != nil {
		return domain.RepoReadme{}, err
	}
	savedPath := strings.TrimSpace(resp.Content.Path)
	if savedPath == "" {
		savedPath = path
	}
	return domain.RepoReadme{
		Platform: domain.PlatformGitHub,
		Owner:    owner,
		Repo:     repo,
		Path:     savedPath,
		SHA:      resp.Content.SHA,
		Content:  req.Content,
		Exists:   true,
	}, nil
}

// UpdateRelease edits an existing release's title, notes, tag, or prerelease flag on GitHub.
func (c *Client) UpdateRelease(ctx context.Context, owner, repo string, releaseID int64, req domain.UpdateReleaseRequest) (domain.Release, error) {
	if releaseID <= 0 {
		return domain.Release{}, domain.NewAppError("github_invalid_release", "Release ID 无效", "请刷新后重试。", 0, domain.ErrValidationFailed)
	}
	payload := map[string]any{
		"name":       req.Name,
		"body":       req.Body,
		"prerelease": req.Prerelease,
	}
	if tag := strings.TrimSpace(req.TagName); tag != "" {
		payload["tag_name"] = tag
	}
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
		"/releases/" + strconv.FormatInt(releaseID, 10)
	var updated apiRelease
	if _, err := c.doJSONWithBody(ctx, http.MethodPatch, endpoint, payload, &updated); err != nil {
		return domain.Release{}, err
	}
	return normalizeGitHubRelease(updated), nil
}

// DeleteRelease deletes a release on GitHub by ID.
func (c *Client) DeleteRelease(ctx context.Context, owner, repo string, releaseID int64) error {
	if releaseID <= 0 {
		return domain.NewAppError("github_invalid_release", "Release ID 无效", "请刷新后重试。", 0, domain.ErrValidationFailed)
	}
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
		"/releases/" + strconv.FormatInt(releaseID, 10)
	_, err := c.doJSONWithBody(ctx, http.MethodDelete, endpoint, nil, nil)
	return err
}

func normalizeGitHubRepo(r apiRepo) domain.Repo {
	cloneURL := strings.TrimSpace(r.CloneURL)
	sshURL := strings.TrimSpace(r.SSHURL)
	if cloneURL == "" && r.Owner.Login != "" && r.Name != "" {
		cloneURL = "https://github.com/" + r.Owner.Login + "/" + r.Name + ".git"
	}
	if sshURL == "" && r.Owner.Login != "" && r.Name != "" {
		sshURL = "git@github.com:" + r.Owner.Login + "/" + r.Name + ".git"
	}
	return domain.Repo{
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
	}
}

func normalizeGitHubRelease(r apiRelease) domain.Release {
	assets := make([]domain.ReleaseAsset, 0, len(r.Assets))
	for _, a := range r.Assets {
		dlURL := a.BrowserDownloadURL
		if dlURL == "" {
			dlURL = a.URL
		}
		assets = append(assets, domain.ReleaseAsset{
			ID:          a.ID,
			Name:        a.Name,
			Size:        a.Size,
			ContentType: a.ContentType,
			DownloadURL: dlURL,
			Oversized:   a.Size > domain.MaxReleaseAssetBytes,
		})
	}
	return domain.Release{
		ID:              r.ID,
		TagName:         r.TagName,
		Name:            r.Name,
		Body:            r.Body,
		Draft:           r.Draft,
		Prerelease:      r.Prerelease,
		TargetCommitish: r.TargetCommitish,
		PublishedAt:     r.PublishedAt,
		CreatedAt:       r.CreatedAt,
		Assets:          assets,
	}
}

func decodeBase64Content(raw, encoding string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if encoding != "" && !strings.EqualFold(encoding, "base64") {
		return raw, nil
	}
	cleaned := strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(raw)
	b, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func escapePathSegments(p string) string {
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	return strings.Join(parts, "/")
}
