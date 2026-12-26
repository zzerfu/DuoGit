package syncer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"duogit/internal/domain"
	"duogit/internal/gitee"
	"duogit/internal/gitexec"
	"duogit/internal/store"
)

// GiteeRepoWriter defines Gitee operations needed for code mirroring.
type GiteeRepoWriter interface {
	GetRepo(ctx context.Context, owner, repo string) (domain.Repo, error)
	CreateRepo(ctx context.Context, req gitee.CreateRepoRequest) (domain.Repo, error)
	UpdateRepo(ctx context.Context, owner, repo string, req gitee.UpdateRepoRequest) (domain.Repo, error)
}

// GitMirrorEngine abstracts gitexec.BarePool for testing.
type GitMirrorEngine interface {
	FetchMirror(ctx context.Context, repoKey string, opts gitexec.FetchOptions) (string, error)
	ScanOversizedBlobs(ctx context.Context, bareDir string, maxBytes int64) ([]domain.OversizedBlob, error)
	PushMirror(ctx context.Context, bareDir string, opts gitexec.PushOptions) error
}

// SyncStateRecorder persists last successful sync metadata.
type SyncStateRecorder interface {
	RecordSync(repoKey string, rec store.RepoSyncRecord) error
}

// CodeSyncParams supplies inputs for mirroring a single repository's code & tags.
type CodeSyncParams struct {
	TaskID          string
	Pair            domain.RepoPair
	Options         domain.SyncOptions
	Transport       domain.GitTransport
	GitHubProxy     domain.ProxyConfig
	GiteeProxy      domain.ProxyConfig
	GitHubToken     string
	GiteeUsername   string
	GiteeToken      string
	MaxGitBlobBytes int64
	OnStage         func(stage string, progress float64, message string)
}

// CodeSyncer orchestrates Gitee auto-creation/metadata sync, bare mirror fetch,
// 50MB Git blob pre-flight checking, and proxy-isolated Gitee mirror pushing.
type CodeSyncer struct {
	giteeWriter GiteeRepoWriter
	gitEngine   GitMirrorEngine
	state       SyncStateRecorder
	sink        EventSink
	gitSem      chan struct{}
}

// NewCodeSyncer creates a CodeSyncer. If gitSem is nil, an internal semaphore of capacity 2 is used.
func NewCodeSyncer(giteeWriter GiteeRepoWriter, gitEngine GitMirrorEngine, state SyncStateRecorder, sink EventSink, gitSem chan struct{}) *CodeSyncer {
	if sink == nil {
		sink = NoopEventSink{}
	}
	if gitSem == nil {
		gitSem = make(chan struct{}, 2)
	}
	return &CodeSyncer{
		giteeWriter: giteeWriter,
		gitEngine:   gitEngine,
		state:       state,
		sink:        sink,
		gitSem:      gitSem,
	}
}

// SyncRepoCode ensures the target Gitee repository exists, mirrors branches & tags from GitHub
// into the bare cache pool, verifies no blobs exceed MaxGitBlobBytes (50MB), and pushes to Gitee.
func (s *CodeSyncer) SyncRepoCode(ctx context.Context, p CodeSyncParams) (domain.RepoPair, error) {
	if p.Pair.GitHub == nil {
		return p.Pair, domain.NewAppError("missing_github_repo", "缺少源 GitHub 仓库信息", "请先刷新双边仓库列表。", 0, domain.ErrNotFound)
	}
	pair := clonePair(p.Pair)
	gh := pair.GitHub

	reportStage := func(stage string, progress float64, msg string) {
		if p.OnStage != nil {
			p.OnStage(stage, progress, msg)
		}
	}
	emitLog := func(level, source, line string) {
		s.sink.Emit(EventLog, domain.LogEvent{
			TaskID:    p.TaskID,
			RepoKey:   pair.Key,
			Level:     level,
			Source:    source,
			Line:      line,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
	}

	// Step 1: Auto-create or sync metadata on Gitee.
	if pair.Gitee == nil {
		if s.giteeWriter == nil {
			return pair, domain.NewAppError("gitee_not_configured", "尚未配置 Gitee 私人令牌", "请在设置中配置并校验 Gitee Private Token。", 0, domain.ErrNotConfigured)
		}
		targetPath := gh.Name
		if pair.Mapping != nil && strings.TrimSpace(pair.Mapping.GiteePath) != "" {
			targetPath = strings.TrimSpace(pair.Mapping.GiteePath)
		}
		targetPrivate := resolveCreatePrivate(p.Options, gh.Private)
		visLabel := "公开"
		if targetPrivate {
			visLabel = "私有"
		}
		reportStage("create_repo", 10, fmt.Sprintf("正在 Gitee 自动建仓: %s（%s）", targetPath, visLabel))
		emitLog("info", "gitee", fmt.Sprintf("正在创建 Gitee 仓库 %s (visibility=%s, private=%v)...", targetPath, p.Options.NewRepoVisibility, targetPrivate))

		created, err := s.giteeWriter.CreateRepo(ctx, gitee.CreateRepoRequest{
			Name:        targetPath,
			Path:        targetPath,
			Description: gh.Description,
			Homepage:    gh.Homepage,
			Private:     targetPrivate,
			AutoInit:    false,
		})
		if err != nil {
			// Recover automatically if Gitee reports the repo already exists (e.g., created on a previous partial attempt).
			if errors.Is(err, domain.ErrValidationFailed) && isRepoAlreadyExistsError(err) {
				targetOwner := strings.TrimSpace(p.GiteeUsername)
				if pair.Mapping != nil && strings.TrimSpace(pair.Mapping.GiteeOwner) != "" {
					targetOwner = strings.TrimSpace(pair.Mapping.GiteeOwner)
				}
				if targetOwner != "" {
					if existing, getErr := s.giteeWriter.GetRepo(ctx, targetOwner, targetPath); getErr == nil {
						pair.Gitee = &existing
						emitLog("info", "gitee", fmt.Sprintf("Gitee 目标仓库 %s 已存在，已自动关联并继续同步...", existing.FullName))
					} else {
						return pair, err
					}
				} else {
					return pair, err
				}
			} else {
				return pair, err
			}
		} else {
			pair.Gitee = &created
			emitLog("info", "gitee", fmt.Sprintf("已创建 Gitee 仓库 %s", created.FullName))
		}
	} else if s.giteeWriter != nil && needsMetadataSync(gh, pair.Gitee) {
		reportStage("create_repo", 10, "正在同步仓库描述与元数据...")
		emitLog("info", "gitee", fmt.Sprintf("正在更新 %s 的描述/主页元数据...", pair.Gitee.FullName))
		updated, err := s.giteeWriter.UpdateRepo(ctx, pair.Gitee.Owner, pair.Gitee.Path, gitee.UpdateRepoRequest{
			Name:        pair.Gitee.Name,
			Description: gh.Description,
			Homepage:    gh.Homepage,
			Private:     pair.Gitee.Private,
		})
		if err != nil {
			if ctx.Err() != nil {
				return pair, domain.ErrCancelled
			}
			// Metadata update failure should warn loudly without blocking code sync.
			emitLog("warn", "gitee", fmt.Sprintf("元数据同步失败（将继续同步代码）: %v", err))
		} else {
			pair.Gitee = &updated
		}
	}

	// Step 2: Acquire bounded Git semaphore (<= 2 concurrent git operations).
	reportStage("git_fetch", 20, "等待 Git 同步通道...")
	select {
	case s.gitSem <- struct{}{}:
		defer func() { <-s.gitSem }()
	case <-ctx.Done():
		return pair, domain.ErrCancelled
	}

	// Step 3: Fetch/clone bare mirror from GitHub (isolated proxy).
	ghURL, ghToken := resolveRemoteURL(gh, "github.com", p.Transport, p.GitHubToken)
	if ghURL == "" {
		return pair, domain.NewAppError("github_url_missing",
			"无法确定 GitHub 仓库克隆地址",
			"请刷新双边仓库列表后重试。",
			0, domain.ErrValidationFailed)
	}
	reportStage("git_fetch", 30, fmt.Sprintf("正在从 GitHub 拉取镜像 (%s)...", p.Transport))
	emitLog("info", "git", fmt.Sprintf("从 GitHub 拉取 Bare 镜像: %s", ghURL))

	bareDir, err := s.gitEngine.FetchMirror(ctx, pair.Key, gitexec.FetchOptions{
		SourceURL: ghURL,
		ProxyCfg:  p.GitHubProxy,
		AuthHost:  "github.com",
		Username:  "x-access-token",
		Token:     ghToken,
		OnLog: func(stream, line string) {
			emitLog(stream, "git", line)
		},
	})
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return pair, domain.ErrCancelled
		}
		return pair, err
	}

	// Step 4: Pre-flight scan for >50MB Git blobs.
	maxBlob := p.MaxGitBlobBytes
	if maxBlob <= 0 {
		maxBlob = domain.MaxGitBlobBytes
	}
	reportStage("preflight", 60, "正在执行 50MB 大文件预检...")
	emitLog("info", "syncer", "扫描 Bare 仓库历史对象体积...")

	blobs, err := s.gitEngine.ScanOversizedBlobs(ctx, bareDir, maxBlob)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return pair, domain.ErrCancelled
		}
		return pair, err
	}
	pair.Preflight = domain.EvaluatePreflight(pair.ReleaseDiff, blobs)
	if pair.Preflight.HasGitRisk {
		for _, b := range pair.Preflight.OversizedBlobs {
			emitLog("error", "syncer", fmt.Sprintf("超限对象: %s (%s, %d bytes)", b.Path, b.SHA, b.Size))
		}
		domain.ComputeRepoStatus(&pair)
		return pair, domain.NewAppError(
			"git_blob_too_large",
			fmt.Sprintf("检测到 %d 个超过 50MB 的 Git 历史对象，已中止推送", len(pair.Preflight.OversizedBlobs)),
			"Gitee 普通仓库限制单文件不超过 50MB，请在详情抽屉查看超限文件路径并清理后再试。",
			0, domain.ErrFileTooLarge,
		)
	}

	// Step 5: Push mirror to Gitee (proxy strictly stripped).
	gt := pair.Gitee
	gtURL, gtToken := resolveRemoteURL(gt, "gitee.com", p.Transport, p.GiteeToken)
	if gtURL == "" {
		return pair, domain.NewAppError("gitee_url_missing",
			"无法确定 Gitee 仓库推送地址",
			"请检查 Gitee 仓库 owner/path 并刷新双边列表后重试。",
			0, domain.ErrValidationFailed)
	}
	gtUser := strings.TrimSpace(p.GiteeUsername)
	if gtUser == "" {
		gtUser = gt.Owner
	}

	reportStage("git_push", 75, fmt.Sprintf("正在推送镜像至 Gitee: %s", gt.FullName))
	emitLog("info", "git", fmt.Sprintf("推送 Bare 镜像到 Gitee: %s", gtURL))

	if err := s.gitEngine.PushMirror(ctx, bareDir, gitexec.PushOptions{
		TargetURL: gtURL,
		ProxyCfg:  p.GiteeProxy,
		AuthHost:  "gitee.com",
		Username:  gtUser,
		Token:     gtToken,
		OnLog: func(stream, line string) {
			emitLog(stream, "git", line)
		},
	}); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return pair, domain.ErrCancelled
		}
		return pair, err
	}

	// Step 6: Persist sync record.
	now := time.Now().UTC().Format(time.RFC3339)
	pair.LastSyncedAt = now
	if s.state != nil {
		if err := s.state.RecordSync(pair.Key, store.RepoSyncRecord{
			LastSyncedAt: now,
			LastHeadSHA:  gh.HeadSHA,
		}); err != nil {
			emitLog("warn", "syncer", fmt.Sprintf("保存本地同步记录失败: %v", err))
		}
	}
	domain.ComputeRepoStatus(&pair)
	reportStage("done", 100, "代码与标签镜像同步完成")
	emitLog("info", "syncer", fmt.Sprintf("仓库 %s 同步完成。", pair.Key))
	return pair, nil
}

func resolveCreatePrivate(opts domain.SyncOptions, sourcePrivate bool) bool {
	if opts.NewRepoVisibility != "" {
		return domain.ResolveTargetPrivate(opts.NewRepoVisibility, sourcePrivate)
	}
	return opts.CreatePrivateRepo
}

func needsMetadataSync(gh, gt *domain.Repo) bool {
	if gh == nil || gt == nil {
		return false
	}
	return strings.TrimSpace(gh.Description) != strings.TrimSpace(gt.Description) ||
		strings.TrimSpace(gh.Homepage) != strings.TrimSpace(gt.Homepage)
}

func isRepoAlreadyExistsError(err error) bool {
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "已存在同地址仓库") ||
		strings.Contains(low, "already exists") ||
		strings.Contains(low, "has already been taken")
}

func resolveRemoteURL(repo *domain.Repo, host string, transport domain.GitTransport, token string) (remoteURL, effectiveToken string) {
	if repo == nil {
		return "", ""
	}
	slug := strings.TrimSpace(repo.Path)
	if slug == "" {
		slug = strings.TrimSpace(repo.Name)
	}
	owner := strings.TrimSpace(repo.Owner)

	if transport == domain.TransportSSH {
		if u := strings.TrimSpace(repo.SSHURL); u != "" {
			return u, ""
		}
		if owner != "" && slug != "" {
			return fmt.Sprintf("git@%s:%s/%s.git", host, owner, slug), ""
		}
		return "", ""
	}

	if u := strings.TrimSpace(repo.CloneURL); u != "" {
		return u, token
	}
	if h := strings.TrimSpace(repo.HTMLURL); strings.HasPrefix(h, "http://") || strings.HasPrefix(h, "https://") {
		if strings.HasSuffix(strings.ToLower(h), ".git") {
			return h, token
		}
		return strings.TrimRight(h, "/") + ".git", token
	}
	if owner != "" && slug != "" {
		return fmt.Sprintf("https://%s/%s/%s.git", host, owner, slug), token
	}
	return "", ""
}
