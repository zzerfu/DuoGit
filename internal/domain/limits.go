package domain

import "fmt"

// Gitee repository and release asset limits.
const (
	MaxGitBlobBytes         int64 = 50 * 1024 * 1024
	MaxReleaseAssetBytes    int64 = 100 * 1024 * 1024
	MaxRepoAssetsTotalBytes int64 = 1024 * 1024 * 1024
	// DefaultSplitVolumeBytes (95MB decimal) stays safely under Gitee's 100MB limit
	// regardless of decimal vs binary MB enforcement and multipart framing overhead.
	DefaultSplitVolumeBytes int64 = 95 * 1000 * 1000
)

// EvaluatePreflight computes risk flags and user-facing warnings for Git blobs
// and pending Release assets against Gitee limits.
func EvaluatePreflight(diff *ReleaseDiff, blobs []OversizedBlob) *PreflightReport {
	report := &PreflightReport{}

	for _, b := range blobs {
		if b.Size > MaxGitBlobBytes {
			report.HasGitRisk = true
			report.OversizedBlobs = append(report.OversizedBlobs, b)
		}
	}
	if report.HasGitRisk {
		report.Warnings = append(report.Warnings,
			fmt.Sprintf("检测到 %d 个超过 50MB 的 Git 对象，推送至 Gitee 可能被拒绝。", len(report.OversizedBlobs)))
	}

	if diff != nil {
		report.ProjectedTotalBytes = diff.ExistingAssetSum + diff.PendingAssetSum

		for _, item := range diff.Items {
			for _, assetDiff := range item.MissingAssets {
				if assetDiff.Asset.Size > MaxReleaseAssetBytes {
					report.HasAssetSizeRisk = true
					asset := assetDiff.Asset
					asset.Oversized = true
					report.OversizedAssets = append(report.OversizedAssets, asset)
				}
			}
		}

		if report.HasAssetSizeRisk {
			report.Warnings = append(report.Warnings,
				fmt.Sprintf("有 %d 个待同步 Release 附件超过单文件 100MB 限制。", len(report.OversizedAssets)))
		}
		if report.ProjectedTotalBytes > MaxRepoAssetsTotalBytes {
			report.HasRepoTotalSizeRisk = true
			report.Warnings = append(report.Warnings,
				fmt.Sprintf("同步后仓库 Release 附件总体积预计达 %s，超过 Gitee 单仓 1GB 限制。", formatBytes(report.ProjectedTotalBytes)))
		}
	}

	return report
}

func formatBytes(bytes int64) string {
	const (
		kb = 1024.0
		mb = 1024.0 * kb
		gb = 1024.0 * mb
	)
	f := float64(bytes)
	switch {
	case f >= gb:
		return fmt.Sprintf("%.2f GB", f/gb)
	case f >= mb:
		return fmt.Sprintf("%.1f MB", f/mb)
	case f >= kb:
		return fmt.Sprintf("%.1f KB", f/kb)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
