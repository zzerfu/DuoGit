package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"duogit/internal/domain"
)

type apiReleaseAsset struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	ContentType        string `json:"content_type"`
	BrowserDownloadURL string `json:"browser_download_url"`
	URL                string `json:"url"`
}

type apiRelease struct {
	ID              int64             `json:"id"`
	TagName         string            `json:"tag_name"`
	Name            string            `json:"name"`
	Body            string            `json:"body"`
	Draft           bool              `json:"draft"`
	Prerelease      bool              `json:"prerelease"`
	TargetCommitish string            `json:"target_commitish"`
	PublishedAt     string            `json:"published_at"`
	CreatedAt       string            `json:"created_at"`
	Assets          []apiReleaseAsset `json:"assets"`
}

// ListReleases fetches all releases (including drafts so domain can record skipped counts)
// following Link header pagination.
func (c *Client) ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error) {
	nextURL := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/releases?per_page=100"
	var out []domain.Release

	for nextURL != "" {
		var page []apiRelease
		headers, err := c.doJSON(ctx, http.MethodGet, nextURL, &page)
		if err != nil {
			return nil, err
		}
		for _, r := range page {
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
			out = append(out, domain.Release{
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
			})
		}
		nextURL = parseNextLink(headers.Get("Link"))
	}
	return out, nil
}

// DownloadAsset streams a release binary asset using Accept: application/octet-stream.
// Cross-host redirects automatically strip Authorization while preserving the GitHub proxy transport.
func (c *Client) DownloadAsset(ctx context.Context, owner, repo string, assetID int64) (io.ReadCloser, int64, error) {
	endpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
		"/releases/assets/" + strconv.FormatInt(assetID, 10)
	req, err := c.newRequest(ctx, http.MethodGet, endpoint, "application/octet-stream")
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.downloadClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("download github asset %d: %w", assetID, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, 0, mapHTTPError(resp)
	}
	return resp.Body, resp.ContentLength, nil
}
