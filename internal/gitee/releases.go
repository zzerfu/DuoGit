package gitee

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"duogit/internal/domain"
)

type apiRelease struct {
	ID              int64  `json:"id"`
	TagName         string `json:"tag_name"`
	Name            string `json:"name"`
	Body            string `json:"body"`
	Prerelease      bool   `json:"prerelease"`
	TargetCommitish string `json:"target_commitish"`
	CreatedAt       string `json:"created_at"`
}

type apiAttachFile struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// CreateReleaseRequest defines parameters for creating a Gitee release.
type CreateReleaseRequest struct {
	TagName         string `json:"tag_name"`
	Name            string `json:"name"`
	Body            string `json:"body"`
	TargetCommitish string `json:"target_commitish,omitempty"`
	Prerelease      bool   `json:"prerelease"`
}

// ListReleases fetches all releases on Gitee using total_page pagination.
// Call ListAttachFiles separately to retrieve user-uploaded binary attachments
// (not Gitee's auto-generated source tarballs/zipballs).
func (c *Client) ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error) {
	const perPage = 100
	var out []domain.Release

	for pageNum := 1; ; pageNum++ {
		endpoint := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=%d&page=%d",
			c.baseURL, url.PathEscape(owner), url.PathEscape(repo), perPage, pageNum)
		var page []apiRelease
		headers, err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &page)
		if err != nil {
			return nil, err
		}
		for _, r := range page {
			out = append(out, domain.Release{
				ID:              r.ID,
				TagName:         r.TagName,
				Name:            r.Name,
				Body:            r.Body,
				Prerelease:      r.Prerelease,
				TargetCommitish: r.TargetCommitish,
				CreatedAt:       r.CreatedAt,
				PublishedAt:     r.CreatedAt,
			})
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

// ListAttachFiles retrieves real user-uploaded binary attachments for a Gitee release.
func (c *Client) ListAttachFiles(ctx context.Context, owner, repo string, releaseID int64) ([]domain.ReleaseAsset, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/%s/attach_files",
		c.baseURL, url.PathEscape(owner), url.PathEscape(repo), strconv.FormatInt(releaseID, 10))
	var items []apiAttachFile
	if _, err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &items); err != nil {
		return nil, err
	}
	out := make([]domain.ReleaseAsset, 0, len(items))
	for _, a := range items {
		out = append(out, domain.ReleaseAsset{
			ID:          a.ID,
			Name:        a.Name,
			Size:        a.Size,
			DownloadURL: a.BrowserDownloadURL,
			Oversized:   a.Size > domain.MaxReleaseAssetBytes,
		})
	}
	return out, nil
}

// CreateRelease creates a release on Gitee, applying non-empty fallbacks for name and body.
func (c *Client) CreateRelease(ctx context.Context, owner, repo string, req CreateReleaseRequest) (domain.Release, error) {
	if strings.TrimSpace(req.Name) == "" {
		req.Name = req.TagName
	}
	if strings.TrimSpace(req.Body) == "" {
		req.Body = "-"
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases", c.baseURL, url.PathEscape(owner), url.PathEscape(repo))
	var created apiRelease
	if _, err := c.doJSON(ctx, http.MethodPost, endpoint, req, &created); err != nil {
		return domain.Release{}, err
	}
	return domain.Release{
		ID:              created.ID,
		TagName:         created.TagName,
		Name:            created.Name,
		Body:            created.Body,
		Prerelease:      created.Prerelease,
		TargetCommitish: created.TargetCommitish,
		CreatedAt:       created.CreatedAt,
		PublishedAt:     created.CreatedAt,
	}, nil
}

// UploadAttachFile streams a single release attachment as multipart/form-data (field "file")
// with an exact pre-computed Content-Length so large files never buffer in memory or use chunked encoding.
func (c *Client) UploadAttachFile(ctx context.Context, owner, repo string, releaseID int64, fileName string, fileSize int64, content io.Reader) (domain.ReleaseAsset, error) {
	var headBuf bytes.Buffer
	mw := multipart.NewWriter(&headBuf)
	boundary := mw.Boundary()

	// Write part header only, then stream content, then closing boundary.
	safeName := strings.NewReplacer("\\", "_", "\"", "_", "\r", "_", "\n", "_").Replace(fileName)
	fmt.Fprintf(&headBuf, "--%s\r\nContent-Disposition: form-data; name=\"file\"; filename=\"%s\"\r\nContent-Type: application/octet-stream\r\n\r\n", boundary, safeName)
	tail := []byte(fmt.Sprintf("\r\n--%s--\r\n", boundary))

	totalLen := int64(headBuf.Len()) + fileSize + int64(len(tail))
	body := io.MultiReader(bytes.NewReader(headBuf.Bytes()), content, bytes.NewReader(tail))

	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/%s/attach_files",
		c.baseURL, url.PathEscape(owner), url.PathEscape(repo), strconv.FormatInt(releaseID, 10))
	req, err := c.newRequest(ctx, http.MethodPost, endpoint, body, mw.FormDataContentType())
	if err != nil {
		return domain.ReleaseAsset{}, err
	}
	req.ContentLength = totalLen

	resp, err := c.uploadClient.Do(req)
	if err != nil {
		return domain.ReleaseAsset{}, fmt.Errorf("upload gitee attach_file %s: %w", fileName, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.ReleaseAsset{}, mapHTTPError(resp)
	}

	var uploaded apiAttachFile
	if err := json.NewDecoder(resp.Body).Decode(&uploaded); err != nil {
		return domain.ReleaseAsset{}, fmt.Errorf("decode gitee attach_file response: %w", err)
	}
	return domain.ReleaseAsset{
		ID:          uploaded.ID,
		Name:        uploaded.Name,
		Size:        uploaded.Size,
		DownloadURL: uploaded.BrowserDownloadURL,
	}, nil
}
