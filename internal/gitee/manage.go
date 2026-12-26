package gitee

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

// DeleteRepo permanently deletes a repository on Gitee.
func (c *Client) DeleteRepo(ctx context.Context, owner, repo string) error {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return domain.NewAppError("gitee_invalid_repo", "仓库路径不能为空", "请检查目标仓库名称。", 0, domain.ErrValidationFailed)
	}
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	if _, err := c.doJSON(ctx, http.MethodDelete, endpoint, nil, nil); err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return domain.NewAppError("gitee_delete_forbidden",
				"Gitee 权限不足，无法删除仓库 (403)",
				"请确认 Gitee 私人令牌已勾选删除仓库所需权限（projects）。",
				http.StatusForbidden, domain.ErrForbidden)
		}
		return err
	}
	return nil
}

// GetReadme fetches and decodes the repository README from Gitee.
// Missing READMEs return Exists=false with default Path "README.md" instead of an error.
func (c *Client) GetReadme(ctx context.Context, owner, repo string) (domain.RepoReadme, error) {
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/readme"
	var raw apiReadme
	if _, err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.RepoReadme{
				Platform: domain.PlatformGitee,
				Owner:    owner,
				Repo:     repo,
				Path:     "README.md",
				Exists:   false,
			}, nil
		}
		return domain.RepoReadme{}, err
	}
	if strings.TrimSpace(raw.Path) == "" && strings.TrimSpace(raw.SHA) == "" && strings.TrimSpace(raw.Content) == "" {
		return domain.RepoReadme{
			Platform: domain.PlatformGitee,
			Owner:    owner,
			Repo:     repo,
			Path:     "README.md",
			Exists:   false,
		}, nil
	}
	content, err := decodeBase64Content(raw.Content, raw.Encoding)
	if err != nil {
		return domain.RepoReadme{}, fmt.Errorf("decode gitee readme: %w", err)
	}
	path := strings.TrimSpace(raw.Path)
	if path == "" {
		path = "README.md"
	}
	return domain.RepoReadme{
		Platform: domain.PlatformGitee,
		Owner:    owner,
		Repo:     repo,
		Path:     path,
		SHA:      raw.SHA,
		Content:  content,
		Exists:   true,
	}, nil
}

// UpdateReadme creates (POST when sha is empty) or updates (PUT when sha is provided)
// the README file on Gitee via the Open API v5 Contents endpoint.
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
	if branch := strings.TrimSpace(req.Branch); branch != "" {
		payload["branch"] = branch
	}

	method := http.MethodPost
	if sha := strings.TrimSpace(req.SHA); sha != "" {
		method = http.MethodPut
		payload["sha"] = sha
	}

	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/contents/" + escapePathSegments(path)
	var resp apiContentWriteResponse
	if _, err := c.doJSON(ctx, method, endpoint, payload, &resp); err != nil {
		return domain.RepoReadme{}, err
	}
	savedPath := strings.TrimSpace(resp.Content.Path)
	if savedPath == "" {
		savedPath = path
	}
	return domain.RepoReadme{
		Platform: domain.PlatformGitee,
		Owner:    owner,
		Repo:     repo,
		Path:     savedPath,
		SHA:      resp.Content.SHA,
		Content:  req.Content,
		Exists:   true,
	}, nil
}

// UpdateRelease edits an existing release on Gitee via PATCH /repos/{owner}/{repo}/releases/{id}.
func (c *Client) UpdateRelease(ctx context.Context, owner, repo string, releaseID int64, req domain.UpdateReleaseRequest) (domain.Release, error) {
	if releaseID <= 0 {
		return domain.Release{}, domain.NewAppError("gitee_invalid_release", "Release ID 无效", "请刷新后重试。", 0, domain.ErrValidationFailed)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(req.TagName)
	}
	body := req.Body
	if strings.TrimSpace(body) == "" {
		body = "-"
	}
	payload := map[string]any{
		"tag_name":   req.TagName,
		"name":       name,
		"body":       body,
		"prerelease": req.Prerelease,
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/%s",
		c.baseURL, url.PathEscape(owner), url.PathEscape(repo), strconv.FormatInt(releaseID, 10))
	var updated apiRelease
	if _, err := c.doJSON(ctx, http.MethodPatch, endpoint, payload, &updated); err != nil {
		return domain.Release{}, err
	}
	return domain.Release{
		ID:              updated.ID,
		TagName:         updated.TagName,
		Name:            updated.Name,
		Body:            updated.Body,
		Prerelease:      updated.Prerelease,
		TargetCommitish: updated.TargetCommitish,
		CreatedAt:       updated.CreatedAt,
		PublishedAt:     updated.CreatedAt,
	}, nil
}

// DeleteRelease deletes a release on Gitee by ID.
func (c *Client) DeleteRelease(ctx context.Context, owner, repo string, releaseID int64) error {
	if releaseID <= 0 {
		return domain.NewAppError("gitee_invalid_release", "Release ID 无效", "请刷新后重试。", 0, domain.ErrValidationFailed)
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/%s",
		c.baseURL, url.PathEscape(owner), url.PathEscape(repo), strconv.FormatInt(releaseID, 10))
	_, err := c.doJSON(ctx, http.MethodDelete, endpoint, nil, nil)
	return err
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
