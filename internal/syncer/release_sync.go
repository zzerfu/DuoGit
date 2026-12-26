package syncer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"duogit/internal/domain"
	"duogit/internal/gitee"
	"duogit/internal/github"
)

// GitHubReleaseClient defines GitHub operations needed for release & asset mirroring.
type GitHubReleaseClient interface {
	ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error)
	DownloadAsset(ctx context.Context, owner, repo string, assetID int64) (io.ReadCloser, int64, error)
}

// ParallelAssetDownloader is optionally implemented by GitHubReleaseClient
// to accelerate Release asset downloads with concurrent HTTP Range requests.
type ParallelAssetDownloader interface {
	DownloadAssetToFile(ctx context.Context, owner, repo string, assetID int64, dst *os.File, opts github.AssetDownloadOptions) (github.AssetDownloadResult, error)
}

// GiteeReleaseClient defines Gitee operations needed for release & attach_files mirroring.
type GiteeReleaseClient interface {
	ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error)
	ListAttachFiles(ctx context.Context, owner, repo string, releaseID int64) ([]domain.ReleaseAsset, error)
	CreateRelease(ctx context.Context, owner, repo string, req gitee.CreateReleaseRequest) (domain.Release, error)
	UploadAttachFile(ctx context.Context, owner, repo string, releaseID int64, fileName string, fileSize int64, content io.Reader) (domain.ReleaseAsset, error)
}

// ReleaseSyncParams supplies inputs for synchronizing releases and binary assets.
type ReleaseSyncParams struct {
	TaskID            string
	Pair              domain.RepoPair
	Options           domain.SyncOptions
	DownloadThreads   int
	MaxAssetBytes     int64
	MaxRepoTotalBytes int64
	SplitVolumeBytes  int64
	WaitIfPaused      func(ctx context.Context) error
	OnProgress        func(stage string, progress float64, speedBps int64, currentItem, message string)
}

// ReleaseSyncResult summarizes what happened during a release sync run.
type ReleaseSyncResult struct {
	CreatedReleases int
	UploadedAssets  int
	SkippedAssets   []string
	Diff            *domain.ReleaseDiff
	Preflight       *domain.PreflightReport
}

// ReleaseSyncer mirrors missing releases in reverse-chronological order (newest -> oldest)
// with context-aware 1.5–2.0s throttling, 100MB/1GB preflight checks, multi-threaded temp-file
// downloads, and incremental attachment patching without deleting existing releases.
type ReleaseSyncer struct {
	gh            GitHubReleaseClient
	gt            GiteeReleaseClient
	cacheDir      string
	sink          EventSink
	giteeWriteSem chan struct{}
	throttleMin   time.Duration
	throttleMax   time.Duration
}

// NewReleaseSyncer creates a ReleaseSyncer with a bounded Gitee write semaphore (default cap 2).
func NewReleaseSyncer(gh GitHubReleaseClient, gt GiteeReleaseClient, cacheDir string, sink EventSink, giteeWriteSem chan struct{}) *ReleaseSyncer {
	if sink == nil {
		sink = NoopEventSink{}
	}
	if giteeWriteSem == nil {
		giteeWriteSem = make(chan struct{}, 2)
	}
	return &ReleaseSyncer{
		gh:            gh,
		gt:            gt,
		cacheDir:      cacheDir,
		sink:          sink,
		giteeWriteSem: giteeWriteSem,
		throttleMin:   1500 * time.Millisecond,
		throttleMax:   2000 * time.Millisecond,
	}
}

// WithThrottle overrides the inter-write delay range (useful for unit tests).
func (s *ReleaseSyncer) WithThrottle(minDelay, maxDelay time.Duration) *ReleaseSyncer {
	s.throttleMin = minDelay
	if maxDelay < minDelay {
		maxDelay = minDelay
	}
	s.throttleMax = maxDelay
	return s
}

// SyncRepoReleases synchronizes missing releases and missing binary attachments to Gitee.
func (s *ReleaseSyncer) SyncRepoReleases(ctx context.Context, p ReleaseSyncParams) (ReleaseSyncResult, error) {
	var result ReleaseSyncResult
	if p.Pair.GitHub == nil {
		return result, domain.NewAppError("missing_github_repo", "缺少源 GitHub 仓库信息", "请先刷新双边仓库列表。", 0, domain.ErrNotFound)
	}
	if p.Pair.Gitee == nil {
		return result, domain.NewAppError("missing_gitee_repo", "Gitee 目标仓库不存在", "请先同步代码（将自动在 Gitee 建仓并推送 Tags）后再同步 Release。", 0, domain.ErrNotFound)
	}
	if s.gh == nil || s.gt == nil {
		return result, domain.NewAppError("clients_not_configured", "尚未配置双平台 Token", "请在设置中配置并校验 GitHub 与 Gitee 凭证。", 0, domain.ErrNotConfigured)
	}

	gh := p.Pair.GitHub
	gt := p.Pair.Gitee

	maxAsset := p.MaxAssetBytes
	if maxAsset <= 0 {
		maxAsset = domain.MaxReleaseAssetBytes
	}
	maxTotal := p.MaxRepoTotalBytes
	if maxTotal <= 0 {
		maxTotal = domain.MaxRepoAssetsTotalBytes
	}
	splitVolBytes := p.SplitVolumeBytes
	if splitVolBytes <= 0 {
		splitVolBytes = domain.DefaultSplitVolumeBytes
		if maxAsset > 0 && splitVolBytes >= maxAsset {
			// When tests override MaxAssetBytes with small values, keep split volume < maxAsset.
			splitVolBytes = maxAsset - maxAsset/10
			if splitVolBytes <= 0 {
				splitVolBytes = maxAsset
			}
		}
	}
	policy := resolveOversizedPolicy(p.Options)
	downloadThreads := domain.NormalizeDownloadThreads(p.DownloadThreads)

	emitLog := func(level, source, line string) {
		s.sink.Emit(EventLog, domain.LogEvent{
			TaskID:    p.TaskID,
			RepoKey:   p.Pair.Key,
			Level:     level,
			Source:    source,
			Line:      line,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
	}
	report := func(stage string, progress float64, speedBps int64, currentItem, msg string) {
		if p.OnProgress != nil {
			p.OnProgress(stage, progress, speedBps, currentItem, msg)
		}
	}
	waitPaused := func() error {
		if p.WaitIfPaused != nil {
			return p.WaitIfPaused(ctx)
		}
		return ctx.Err()
	}

	report("sync_release", 5, 0, "", "正在拉取两端 Releases 与附件清单...")
	ghReleases, err := s.gh.ListReleases(ctx, gh.Owner, gh.Name)
	if err != nil {
		return result, normalizeCancel(ctx, err)
	}
	gtReleases, err := s.gt.ListReleases(ctx, gt.Owner, gt.Path)
	if err != nil {
		return result, normalizeCancel(ctx, err)
	}
	existingAttachSizes := make(map[int64]map[string]int64, len(gtReleases))
	for i := range gtReleases {
		assets, listErr := s.gt.ListAttachFiles(ctx, gt.Owner, gt.Path, gtReleases[i].ID)
		if listErr != nil {
			return result, normalizeCancel(ctx, listErr)
		}
		gtReleases[i].Assets = assets
		byName := make(map[string]int64, len(assets))
		for _, a := range assets {
			byName[a.Name] = a.Size
		}
		existingAttachSizes[gtReleases[i].ID] = byName
	}

	diff := domain.ComputeReleaseDiff(ghReleases, gtReleases)
	preflight := evaluateWithLimits(diff, maxAsset, maxTotal)
	result.Diff = diff
	result.Preflight = preflight

	if diff.SkippedDrafts > 0 {
		emitLog("info", "syncer", fmt.Sprintf("已自动跳过 %d 个 GitHub 草稿 Release。", diff.SkippedDrafts))
	}
	if len(diff.Items) == 0 {
		emitLog("info", "syncer", "Release 与二进制附件已全部一致，无需同步。")
		report("done", 100, 0, "", "Release 与附件已一致")
		return result, nil
	}

	// Pre-flight guard before any write requests.
	if policy == domain.OversizedPolicyBlock && (preflight.HasAssetSizeRisk || preflight.HasRepoTotalSizeRisk) {
		for _, w := range preflight.Warnings {
			emitLog("warn", "syncer", w)
		}
		if preflight.HasAssetSizeRisk {
			return result, domain.NewAppError(
				"asset_too_large",
				fmt.Sprintf("预检发现 %d 个超过 100MB 的 Release 附件", len(preflight.OversizedAssets)),
				"请在设置中将超 100MB 附件策略设为「分卷压缩」或「跳过超限附件」后再执行同步。",
				0, domain.ErrFileTooLarge,
			)
		}
		return result, domain.NewAppError(
			"repo_assets_limit_exceeded",
			"预检发现同步后仓库 Release 附件总体积超过 1GB",
			"请在设置或详情抽屉调整超限附件处理策略后再执行同步。",
			0, domain.ErrRepoLimitExceeded,
		)
	}
	if policy == domain.OversizedPolicySplit && preflight.HasAssetSizeRisk {
		emitLog("info", "syncer", fmt.Sprintf("检测到 %d 个超过单文件限制的附件，将自动执行分卷压缩后上传。", len(preflight.OversizedAssets)))
	}

	tmpDir := filepath.Join(s.cacheDir, "tmp-assets")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return result, fmt.Errorf("create temp asset directory: %w", err)
	}

	totalSteps := len(diff.Items) + diff.MissingAssets
	if totalSteps < 1 {
		totalSteps = 1
	}
	doneSteps := 0
	accumulatedBytes := diff.ExistingAssetSum
	writesDone := 0

	stepProgress := func() float64 {
		return 10 + (float64(doneSteps)/float64(totalSteps))*88
	}

	// Strictly serial newest-to-oldest loop.
	for _, item := range diff.Items {
		if err := waitPaused(); err != nil {
			return result, domain.ErrCancelled
		}

		releaseID := item.GiteeReleaseID
		if item.Action == "create_release" {
			if writesDone > 0 {
				if err := s.throttle(ctx); err != nil {
					return result, domain.ErrCancelled
				}
			}

			report("sync_release", stepProgress(), 0, item.TagName, fmt.Sprintf("正在按最新版本优先创建 Release: %s", item.TagName))
			emitLog("info", "gitee", fmt.Sprintf("创建 Release %s ...", item.TagName))

			fallbackBranch := gt.DefaultBranch
			if fallbackBranch == "" {
				fallbackBranch = gh.DefaultBranch
			}
			created, err := s.createReleaseWithRetry(ctx, gt.Owner, gt.Path, item.GitHubRelease, fallbackBranch, emitLog)
			if err != nil {
				return result, normalizeCancel(ctx, err)
			}
			releaseID = created.ID
			writesDone++
			result.CreatedReleases++
			emitLog("info", "gitee", fmt.Sprintf("已创建 Release %s (id=%d)", item.TagName, releaseID))
		} else {
			emitLog("info", "syncer", fmt.Sprintf("Release %s 已存在 (id=%d)，执行增量补传附件...", item.TagName, releaseID))
		}
		doneSteps++

		for _, ad := range item.MissingAssets {
			if err := waitPaused(); err != nil {
				return result, domain.ErrCancelled
			}
			asset := ad.Asset
			label := fmt.Sprintf("%s/%s", item.TagName, asset.Name)

			if asset.Size > maxAsset && policy == domain.OversizedPolicySkip {
				reason := fmt.Sprintf("%s (超过单文件限制)", label)
				result.SkippedAssets = append(result.SkippedAssets, reason)
				emitLog("warn", "syncer", fmt.Sprintf("跳过超限附件: %s", reason))
				doneSteps++
				continue
			}
			// For non-split assets, check repo total limit upfront before downloading.
			if asset.Size <= maxAsset && accumulatedBytes+asset.Size > maxTotal {
				reason := fmt.Sprintf("%s (超出单仓总附件限制)", label)
				result.SkippedAssets = append(result.SkippedAssets, reason)
				emitLog("warn", "syncer", fmt.Sprintf("跳过超限附件: %s", reason))
				doneSteps++
				continue
			}
			if asset.Size > maxAsset && accumulatedBytes >= maxTotal {
				reason := fmt.Sprintf("%s (单仓总附件已达上限)", label)
				result.SkippedAssets = append(result.SkippedAssets, reason)
				emitLog("warn", "syncer", fmt.Sprintf("跳过超限附件: %s", reason))
				doneSteps++
				continue
			}

			basePct := stepProgress()
			slicePct := (1.0 / float64(totalSteps)) * 88

			// Phase 1: Download from GitHub into temporary cache file (multi-threaded HTTP Range when supported).
			dlMsg := fmt.Sprintf("正在下载附件 %s ...", label)
			if downloadThreads > 1 {
				dlMsg = fmt.Sprintf("正在多线程下载附件 %s (最多 %d 线程)...", label, downloadThreads)
			}
			tmpPath, actualSize, dlRes, err := s.downloadAssetToTemp(ctx, tmpDir, gh.Owner, gh.Name, asset, downloadThreads, func(transferred, total, speed int64) {
				frac := 0.0
				if total > 0 {
					frac = float64(transferred) / float64(total)
				}
				report("upload_asset", basePct+frac*slicePct*0.45, speed, asset.Name, dlMsg)
			})
			if err != nil {
				return result, normalizeCancel(ctx, err)
			}
			if dlRes.RangeUsed && dlRes.ThreadsUsed > 1 {
				emitLog("info", "github", fmt.Sprintf("多线程下载完成: %s (%d 线程并行, %d bytes)", label, dlRes.ThreadsUsed, actualSize))
			} else {
				emitLog("info", "github", fmt.Sprintf("附件下载完成: %s (单线程, %d bytes)", label, actualSize))
			}

			// Phase 1.5: Split-volume ZIP compression when actualSize exceeds maxAsset and policy == split.
			if actualSize > maxAsset && policy == domain.OversizedPolicySplit {
				report("split_asset", basePct+slicePct*0.5, 0, asset.Name, fmt.Sprintf("正在分卷压缩超限附件 %s ...", label))
				emitLog("info", "syncer", fmt.Sprintf("开始分卷压缩 %s (%d bytes, 单卷上限 %d bytes)...", label, actualSize, splitVolBytes))

				volumes, cleanupSplit, splitErr := CreateSplitZipArchive(ctx, tmpPath, asset.Name, tmpDir, splitVolBytes)
				_ = os.Remove(tmpPath)
				if splitErr != nil {
					return result, normalizeCancel(ctx, splitErr)
				}

				existingMap := existingAttachSizes[releaseID]
				var pendingBytes int64
				for _, vol := range volumes {
					if existingMap != nil {
						if prevSize, exists := existingMap[vol.Name]; exists && prevSize == vol.Size {
							continue
						}
					}
					pendingBytes += vol.Size
				}

				if accumulatedBytes+pendingBytes > maxTotal {
					cleanupSplit()
					reason := fmt.Sprintf("%s (分卷后超出单仓总附件限制)", label)
					result.SkippedAssets = append(result.SkippedAssets, reason)
					emitLog("warn", "syncer", fmt.Sprintf("跳过超限附件: %s", reason))
					doneSteps++
					continue
				}

				if len(volumes) == 1 {
					emitLog("info", "syncer", fmt.Sprintf("附件压缩为单卷 ZIP: %s -> %s (%d bytes)", asset.Name, volumes[0].Name, volumes[0].Size))
				} else {
					emitLog("info", "syncer", fmt.Sprintf("分卷压缩完成: %s -> 共 %d 卷（合并解压: cat %s.zip.* > %s.zip && unzip %s.zip）",
						asset.Name, len(volumes), asset.Name, asset.Name, asset.Name))
				}

				for vi, vol := range volumes {
					if err := waitPaused(); err != nil {
						cleanupSplit()
						return result, domain.ErrCancelled
					}
					if existingMap != nil {
						if prevSize, exists := existingMap[vol.Name]; exists && prevSize == vol.Size {
							emitLog("info", "gitee", fmt.Sprintf("分卷已存在且大小一致，跳过重传: %s", vol.Name))
							continue
						}
					}
					if writesDone > 0 {
						if err := s.throttle(ctx); err != nil {
							cleanupSplit()
							return result, domain.ErrCancelled
						}
					}
					volTag := fmt.Sprintf("%d/%d", vi+1, len(volumes))
					emitLog("info", "gitee", fmt.Sprintf("上传分卷 (%s) %s (%d bytes)...", volTag, vol.Name, vol.Size))
					volBase := basePct + slicePct*0.5 + (float64(vi)/float64(len(volumes)))*slicePct*0.5
					volSpan := (1.0 / float64(len(volumes))) * slicePct * 0.5
					upErr := s.uploadAssetWithRetry(ctx, gt.Owner, gt.Path, releaseID, vol.Name, vol.Path, vol.Size, emitLog, func(transferred, total, speed int64) {
						frac := 0.0
						if total > 0 {
							frac = float64(transferred) / float64(total)
						}
						report("upload_asset", volBase+frac*volSpan, speed, vol.Name, fmt.Sprintf("正在上传分卷 (%s) %s ...", volTag, vol.Name))
					})
					if upErr != nil {
						cleanupSplit()
						return result, normalizeCancel(ctx, upErr)
					}
					accumulatedBytes += vol.Size
					writesDone++
					result.UploadedAssets++
					if existingAttachSizes[releaseID] == nil {
						existingAttachSizes[releaseID] = make(map[string]int64)
					}
					existingAttachSizes[releaseID][vol.Name] = vol.Size
					emitLog("info", "gitee", fmt.Sprintf("分卷上传成功 (%s): %s", volTag, vol.Name))
				}
				cleanupSplit()
				doneSteps++
				continue
			}

			// Re-check actual bytes in case GitHub reported size 0 or non-split oversized asset.
			if actualSize > maxAsset || accumulatedBytes+actualSize > maxTotal {
				_ = os.Remove(tmpPath)
				if policy == domain.OversizedPolicyBlock {
					if actualSize > maxAsset {
						return result, domain.NewAppError("asset_too_large",
							fmt.Sprintf("附件 %s 实际体积超过 100MB 限制", label),
							"请在设置中将超 100MB 附件策略设为「分卷压缩」或「跳过超限附件」后重试。",
							0, domain.ErrFileTooLarge)
					}
					return result, domain.NewAppError("repo_assets_limit_exceeded",
						fmt.Sprintf("附件 %s 将导致仓库总附件超过 1GB 限制", label),
						"请在设置中调整超限附件处理策略后重试。",
						0, domain.ErrRepoLimitExceeded)
				}
				reason := fmt.Sprintf("%s (实际体积超限)", label)
				result.SkippedAssets = append(result.SkippedAssets, reason)
				emitLog("warn", "syncer", fmt.Sprintf("跳过超限附件: %s", reason))
				doneSteps++
				continue
			}

			// Phase 2: Throttle & stream upload to Gitee with exact Content-Length.
			if writesDone > 0 {
				if err := s.throttle(ctx); err != nil {
					_ = os.Remove(tmpPath)
					return result, domain.ErrCancelled
				}
			}

			emitLog("info", "gitee", fmt.Sprintf("上传附件 %s (%d bytes)...", label, actualSize))
			err = s.uploadAssetWithRetry(ctx, gt.Owner, gt.Path, releaseID, asset.Name, tmpPath, actualSize, emitLog, func(transferred, total, speed int64) {
				frac := 0.0
				if total > 0 {
					frac = float64(transferred) / float64(total)
				}
				report("upload_asset", basePct+slicePct*0.5+frac*slicePct*0.5, speed, asset.Name, fmt.Sprintf("正在上传附件 %s ...", label))
			})
			_ = os.Remove(tmpPath)
			if err != nil {
				return result, normalizeCancel(ctx, err)
			}

			accumulatedBytes += actualSize
			writesDone++
			result.UploadedAssets++
			doneSteps++
			emitLog("info", "gitee", fmt.Sprintf("附件上传成功: %s", label))
		}
	}

	summary := fmt.Sprintf("Release 同步完成：新建 %d 个版本，上传 %d 个附件", result.CreatedReleases, result.UploadedAssets)
	if len(result.SkippedAssets) > 0 {
		summary += fmt.Sprintf("，跳过 %d 个超限附件", len(result.SkippedAssets))
	}
	report("done", 100, 0, "", summary)
	emitLog("info", "syncer", summary)
	return result, nil
}

func (s *ReleaseSyncer) acquireGiteeWrite(ctx context.Context) (func(), error) {
	select {
	case s.giteeWriteSem <- struct{}{}:
		return func() { <-s.giteeWriteSem }, nil
	case <-ctx.Done():
		return nil, domain.ErrCancelled
	}
}

func (s *ReleaseSyncer) throttle(ctx context.Context) error {
	if s.throttleMax <= 0 {
		return ctx.Err()
	}
	delay := s.throttleMin
	if s.throttleMax > s.throttleMin {
		span := int64(s.throttleMax - s.throttleMin)
		delay += time.Duration(rand.Int64N(span + 1))
	}
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return domain.ErrCancelled
	}
}

func (s *ReleaseSyncer) createReleaseWithRetry(
	ctx context.Context,
	owner, repo string,
	ghRel domain.Release,
	fallbackBranch string,
	emitLog func(level, source, line string),
) (domain.Release, error) {
	req := gitee.CreateReleaseRequest{
		TagName:         ghRel.TagName,
		Name:            ghRel.Name,
		Body:            ghRel.Body,
		TargetCommitish: ghRel.TargetCommitish,
		Prerelease:      ghRel.Prerelease,
	}
	if req.TargetCommitish == "" {
		req.TargetCommitish = fallbackBranch
	}

	triedFallback := false
	for attempt := 0; attempt < 3; attempt++ {
		release, err := s.acquireGiteeWrite(ctx)
		if err != nil {
			return domain.Release{}, err
		}
		created, callErr := s.gt.CreateRelease(ctx, owner, repo, req)
		release()
		if callErr == nil {
			return created, nil
		}
		if ctx.Err() != nil {
			return domain.Release{}, domain.ErrCancelled
		}
		// Fallback target_commitish to default branch if GitHub's commitish doesn't match on Gitee.
		if !triedFallback && fallbackBranch != "" && req.TargetCommitish != fallbackBranch &&
			(errors.Is(callErr, domain.ErrValidationFailed) || errors.Is(callErr, domain.ErrNotFound)) {
			triedFallback = true
			req.TargetCommitish = fallbackBranch
			emitLog("warn", "gitee", fmt.Sprintf("target_commitish 不可用，回退至默认分支 %s 重试...", fallbackBranch))
			continue
		}
		if !isRetryableError(callErr) || attempt == 2 {
			return domain.Release{}, callErr
		}
		backoff := time.Duration(1<<attempt) * time.Second
		emitLog("warn", "gitee", fmt.Sprintf("创建 Release 遇到限流/临时错误，%v 后重试...", backoff))
		if err := sleepWithContext(ctx, backoff); err != nil {
			return domain.Release{}, domain.ErrCancelled
		}
	}
	return domain.Release{}, domain.ErrRateLimited
}

func (s *ReleaseSyncer) downloadAssetToTemp(
	ctx context.Context,
	tmpDir, owner, repo string,
	asset domain.ReleaseAsset,
	threads int,
	cb ProgressCallback,
) (string, int64, github.AssetDownloadResult, error) {
	tmp, err := os.CreateTemp(tmpDir, "duogit-asset-*")
	if err != nil {
		return "", 0, github.AssetDownloadResult{}, fmt.Errorf("create temp asset file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if pdl, ok := s.gh.(ParallelAssetDownloader); ok {
		dlRes, dlErr := pdl.DownloadAssetToFile(ctx, owner, repo, asset.ID, tmp, github.AssetDownloadOptions{
			ExpectedSize: asset.Size,
			Threads:      threads,
			OnProgress:   cb,
		})
		if dlErr != nil {
			return "", 0, github.AssetDownloadResult{}, normalizeCancel(ctx, dlErr)
		}
		if err := tmp.Close(); err != nil {
			return "", 0, github.AssetDownloadResult{}, fmt.Errorf("close temp asset file: %w", err)
		}
		cleanup = false
		return tmpPath, dlRes.BytesWritten, dlRes, nil
	}

	rc, contentLen, err := s.gh.DownloadAsset(ctx, owner, repo, asset.ID)
	if err != nil {
		return "", 0, github.AssetDownloadResult{}, err
	}
	defer rc.Close()

	expected := asset.Size
	if contentLen > 0 {
		expected = contentLen
	}

	pr := NewProgressReader(ctx, rc, expected, cb)
	buf := make([]byte, 32*1024)
	written, err := io.CopyBuffer(tmp, pr, buf)
	if err != nil {
		return "", 0, github.AssetDownloadResult{}, normalizeCancel(ctx, err)
	}
	if err := tmp.Close(); err != nil {
		return "", 0, github.AssetDownloadResult{}, fmt.Errorf("close temp asset file: %w", err)
	}
	cleanup = false
	return tmpPath, written, github.AssetDownloadResult{BytesWritten: written, ThreadsUsed: 1, RangeUsed: false}, nil
}

func (s *ReleaseSyncer) uploadAssetWithRetry(
	ctx context.Context,
	owner, repo string,
	releaseID int64,
	fileName, tmpPath string,
	fileSize int64,
	emitLog func(level, source, line string),
	cb ProgressCallback,
) error {
	for attempt := 0; attempt < 3; attempt++ {
		f, err := os.Open(tmpPath)
		if err != nil {
			return fmt.Errorf("open temp asset file: %w", err)
		}
		release, lockErr := s.acquireGiteeWrite(ctx)
		if lockErr != nil {
			_ = f.Close()
			return lockErr
		}
		pr := NewProgressReader(ctx, f, fileSize, cb)
		_, callErr := s.gt.UploadAttachFile(ctx, owner, repo, releaseID, fileName, fileSize, pr)
		release()
		_ = f.Close()

		if callErr == nil {
			return nil
		}
		if ctx.Err() != nil {
			return domain.ErrCancelled
		}
		if !isRetryableError(callErr) || attempt == 2 {
			return callErr
		}
		backoff := time.Duration(1<<attempt) * time.Second
		emitLog("warn", "gitee", fmt.Sprintf("上传附件遇到限流/临时错误，%v 后重试...", backoff))
		if err := sleepWithContext(ctx, backoff); err != nil {
			return domain.ErrCancelled
		}
	}
	return domain.ErrRateLimited
}

func evaluateWithLimits(diff *domain.ReleaseDiff, maxAsset, maxTotal int64) *domain.PreflightReport {
	if maxAsset == domain.MaxReleaseAssetBytes && maxTotal == domain.MaxRepoAssetsTotalBytes {
		return domain.EvaluatePreflight(diff, nil)
	}
	report := &domain.PreflightReport{}
	if diff == nil {
		return report
	}
	report.ProjectedTotalBytes = diff.ExistingAssetSum + diff.PendingAssetSum
	for _, item := range diff.Items {
		for _, ad := range item.MissingAssets {
			if ad.Asset.Size > maxAsset {
				report.HasAssetSizeRisk = true
				a := ad.Asset
				a.Oversized = true
				report.OversizedAssets = append(report.OversizedAssets, a)
			}
		}
	}
	if report.HasAssetSizeRisk {
		report.Warnings = append(report.Warnings, fmt.Sprintf("有 %d 个待同步附件超过单文件限制。", len(report.OversizedAssets)))
	}
	if report.ProjectedTotalBytes > maxTotal {
		report.HasRepoTotalSizeRisk = true
		report.Warnings = append(report.Warnings, "同步后仓库 Release 附件总体积超过限制。")
	}
	return report
}

func resolveOversizedPolicy(opts domain.SyncOptions) domain.OversizedAssetPolicy {
	if opts.OversizedPolicy != "" {
		return domain.NormalizeOversizedAssetPolicy(opts.OversizedPolicy)
	}
	if opts.SkipOversizedAssets {
		return domain.OversizedPolicySkip
	}
	return domain.OversizedPolicyBlock
}

func isRetryableError(err error) bool {
	if errors.Is(err, domain.ErrRateLimited) {
		return true
	}
	var appErr *domain.AppError
	if errors.As(err, &appErr) && appErr.StatusCode >= http.StatusInternalServerError {
		return true
	}
	return false
}

func normalizeCancel(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, domain.ErrCancelled) {
		return domain.ErrCancelled
	}
	return err
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return domain.ErrCancelled
	}
}
