package domain

import (
	"fmt"
	"sort"
	"time"
)

// ReleaseAsset represents a downloadable release binary attachment.
type ReleaseAsset struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
	DownloadURL string `json:"downloadUrl"`
	Oversized   bool   `json:"oversized"`
}

// Release represents a normalized release record on GitHub or Gitee.
type Release struct {
	ID              int64          `json:"id"`
	TagName         string         `json:"tagName"`
	Name            string         `json:"name"`
	Body            string         `json:"body"`
	Draft           bool           `json:"draft"`
	Prerelease      bool           `json:"prerelease"`
	TargetCommitish string         `json:"targetCommitish"`
	PublishedAt     string         `json:"publishedAt"`
	CreatedAt       string         `json:"createdAt"`
	Assets          []ReleaseAsset `json:"assets"`
}

// AssetDiffItem describes a single missing or size-mismatched release attachment.
type AssetDiffItem struct {
	Asset     ReleaseAsset `json:"asset"`
	Reason    string       `json:"reason"` // missing | size_mismatch
	Oversized bool         `json:"oversized"`
}

// ReleaseSyncItem describes one planned release synchronization action.
type ReleaseSyncItem struct {
	TagName        string          `json:"tagName"`
	Action         string          `json:"action"` // create_release | patch_assets
	GitHubRelease  Release         `json:"githubRelease"`
	GiteeReleaseID int64           `json:"giteeReleaseId,omitempty"`
	MissingAssets  []AssetDiffItem `json:"missingAssets"`
}

// ReleaseDiff summarizes the difference between GitHub and Gitee releases for a repository.
type ReleaseDiff struct {
	Items            []ReleaseSyncItem `json:"items"`
	MissingReleases  int               `json:"missingReleases"`
	MissingAssets    int               `json:"missingAssets"`
	SkippedDrafts    int               `json:"skippedDrafts"`
	DraftTags        []string          `json:"draftTags,omitempty"`
	ExistingAssetSum int64             `json:"existingAssetSum"`
	PendingAssetSum  int64             `json:"pendingAssetSum"`
}

// OversizedBlob represents a Git object exceeding MaxGitBlobBytes (50MB).
type OversizedBlob struct {
	SHA  string `json:"sha"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// PreflightReport summarizes size/limit risks before mirroring a repository.
type PreflightReport struct {
	HasGitRisk           bool            `json:"hasGitRisk"`
	HasAssetSizeRisk     bool            `json:"hasAssetSizeRisk"`
	HasRepoTotalSizeRisk bool            `json:"hasRepoTotalSizeRisk"`
	OversizedBlobs       []OversizedBlob `json:"oversizedBlobs"`
	OversizedAssets      []ReleaseAsset  `json:"oversizedAssets"`
	ProjectedTotalBytes  int64           `json:"projectedTotalBytes"`
	Warnings             []string        `json:"warnings"`
}

// ComputeReleaseDiff compares GitHub releases against Gitee releases (matched by tag_name).
// Draft releases on GitHub are skipped and counted. Returned Items are sorted strictly
// descending (newest to oldest) by PublishedAt (fallback CreatedAt).
func ComputeReleaseDiff(ghReleases, giteeReleases []Release) *ReleaseDiff {
	diff := &ReleaseDiff{
		Items: []ReleaseSyncItem{},
	}

	giteeByTag := make(map[string]Release, len(giteeReleases))
	for _, r := range giteeReleases {
		giteeByTag[r.TagName] = r
		for _, a := range r.Assets {
			if a.Size > 0 {
				diff.ExistingAssetSum += a.Size
			}
		}
	}

	for _, ghRel := range ghReleases {
		if ghRel.Draft {
			diff.SkippedDrafts++
			if ghRel.TagName != "" {
				diff.DraftTags = append(diff.DraftTags, ghRel.TagName)
			}
			continue
		}

		// Annotate oversized flags on a shallow copy of assets.
		ghCopy := ghRel
		if len(ghRel.Assets) > 0 {
			ghCopy.Assets = make([]ReleaseAsset, len(ghRel.Assets))
			for i, a := range ghRel.Assets {
				a.Oversized = a.Size > MaxReleaseAssetBytes
				ghCopy.Assets[i] = a
			}
		}

		giteeRel, exists := giteeByTag[ghCopy.TagName]
		if !exists {
			item := ReleaseSyncItem{
				TagName:       ghCopy.TagName,
				Action:        "create_release",
				GitHubRelease: ghCopy,
				MissingAssets: make([]AssetDiffItem, 0, len(ghCopy.Assets)),
			}
			for _, a := range ghCopy.Assets {
				item.MissingAssets = append(item.MissingAssets, AssetDiffItem{
					Asset:     a,
					Reason:    "missing",
					Oversized: a.Oversized,
				})
				diff.MissingAssets++
				diff.PendingAssetSum += a.Size
			}
			diff.MissingReleases++
			diff.Items = append(diff.Items, item)
			continue
		}

		// Release exists on Gitee: detect missing or size-mismatched attachments for incremental patching.
		giteeAssets := make(map[string]ReleaseAsset, len(giteeRel.Assets))
		for _, a := range giteeRel.Assets {
			giteeAssets[a.Name] = a
		}

		var missing []AssetDiffItem
		for _, ghAsset := range ghCopy.Assets {
			gtAsset, ok := giteeAssets[ghAsset.Name]
			if !ok {
				// Treat an oversized asset as already synced if its compressed archive
				// (.zip) or complete split volumes (.zip.001..N) already exist on Gitee.
				if ghAsset.Oversized && hasCompleteSplitUpload(ghAsset, giteeAssets) {
					continue
				}
				missing = append(missing, AssetDiffItem{
					Asset:     ghAsset,
					Reason:    "missing",
					Oversized: ghAsset.Oversized,
				})
				diff.MissingAssets++
				diff.PendingAssetSum += ghAsset.Size
			} else if gtAsset.Size > 0 && ghAsset.Size > 0 && gtAsset.Size != ghAsset.Size {
				missing = append(missing, AssetDiffItem{
					Asset:     ghAsset,
					Reason:    "size_mismatch",
					Oversized: ghAsset.Oversized,
				})
				diff.MissingAssets++
				diff.PendingAssetSum += ghAsset.Size
			}
		}

		if len(missing) > 0 {
			diff.Items = append(diff.Items, ReleaseSyncItem{
				TagName:        ghCopy.TagName,
				Action:         "patch_assets",
				GitHubRelease:  ghCopy,
				GiteeReleaseID: giteeRel.ID,
				MissingAssets:  missing,
			})
		}
	}

	sort.SliceStable(diff.Items, func(i, j int) bool {
		ti := releaseSortTime(diff.Items[i].GitHubRelease)
		tj := releaseSortTime(diff.Items[j].GitHubRelease)
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		if diff.Items[i].GitHubRelease.ID != diff.Items[j].GitHubRelease.ID {
			return diff.Items[i].GitHubRelease.ID > diff.Items[j].GitHubRelease.ID
		}
		return diff.Items[i].TagName > diff.Items[j].TagName
	})

	return diff
}

func releaseSortTime(r Release) time.Time {
	if t := parseRFC3339(r.PublishedAt); !t.IsZero() {
		return t
	}
	return parseRFC3339(r.CreatedAt)
}

// hasCompleteSplitUpload checks whether an oversized GitHub asset has already been
// uploaded to Gitee either as a single compressed "<name>.zip" or as contiguous
// split volumes "<name>.zip.001", "<name>.zip.002", ... with a non-truncated tail.
func hasCompleteSplitUpload(ghAsset ReleaseAsset, giteeAssets map[string]ReleaseAsset) bool {
	if single, ok := giteeAssets[ghAsset.Name+".zip"]; ok && (single.Size > 0 || single.ID > 0) {
		return true
	}

	var count int
	var sumBytes int64
	var lastSize int64
	for part := 1; part <= 999; part++ {
		name := fmt.Sprintf("%s.zip.%03d", ghAsset.Name, part)
		a, ok := giteeAssets[name]
		if !ok {
			break
		}
		count++
		if a.Size > 0 {
			sumBytes += a.Size
			lastSize = a.Size
		}
	}
	if count < 2 {
		return false
	}
	// If Gitee reports attachment sizes, verify the final part looks like a tail volume
	// (< DefaultSplitVolumeBytes) or cumulative volume size covers the source asset.
	if sumBytes > 0 && lastSize >= DefaultSplitVolumeBytes && ghAsset.Size > 0 && sumBytes < ghAsset.Size {
		return false
	}
	return true
}
