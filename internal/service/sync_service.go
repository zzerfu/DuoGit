package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"duogit/internal/domain"
	"duogit/internal/syncer"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// SyncService exposes full repository synchronization (code, tags, releases & streaming assets)
// and bounded queue controls (cancel, retry, pause/resume) to Wails v3 bindings.
type SyncService struct {
	rt *Runtime

	mu        sync.Mutex
	scheduler *syncer.Scheduler
}

// NewSyncService creates a SyncService backed by Runtime.
func NewSyncService(rt *Runtime) *SyncService {
	return &SyncService{rt: rt}
}

func (s *SyncService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	sched := s.ensureScheduler()
	sched.Start(ctx)
	return nil
}

func (s *SyncService) ServiceShutdown() error {
	s.mu.Lock()
	sched := s.scheduler
	s.mu.Unlock()
	if sched != nil {
		sched.Shutdown()
	}
	return nil
}

func (s *SyncService) ensureScheduler() *syncer.Scheduler {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scheduler != nil {
		return s.scheduler
	}
	s.rt.mu.RLock()
	sink := s.rt.sink
	s.rt.mu.RUnlock()
	s.scheduler = syncer.NewScheduler(4, sink, s.executeTask)
	return s.scheduler
}

// SyncRepo enqueues a sync task for a single repository.
// taskType must be one of "full", "code", or "release".
// oversizedPolicy may be "split", "skip", "block", or "" (use configured default).
func (s *SyncService) SyncRepo(repoKey string, taskType string, oversizedPolicy string) (domain.SyncTask, error) {
	key := strings.TrimSpace(repoKey)
	if key == "" {
		return domain.SyncTask{}, fmt.Errorf("repoKey 不能为空")
	}

	comp, err := s.rt.ensureComparator()
	if err != nil {
		return domain.SyncTask{}, err
	}
	if _, ok := comp.GetPair(key); !ok {
		return domain.SyncTask{}, domain.NewAppError("repo_not_found",
			fmt.Sprintf("未找到仓库 %s", key),
			"请先刷新双边仓库列表后重试。",
			0, domain.ErrNotFound)
	}

	cfg, err := s.rt.loadConfig()
	if err != nil {
		return domain.SyncTask{}, err
	}
	if domain.IsRepoExcluded(key, cfg.ExcludedRepos) {
		return domain.SyncTask{}, domain.NewAppError("repo_excluded",
			fmt.Sprintf("仓库 %s 已被排除，无法同步", key),
			"如需同步该仓库，请前往「偏好设置 → 同步 → 排除仓库」中移除。",
			0, domain.ErrValidationFailed)
	}
	gtTok, err := s.rt.creds.GetToken(domain.PlatformGitee)
	if err != nil {
		return domain.SyncTask{}, err
	}
	if strings.TrimSpace(gtTok) == "" {
		return domain.SyncTask{}, domain.NewAppError("gitee_not_configured",
			"尚未配置 Gitee 私人令牌",
			"请在设置中配置并校验 Gitee Private Token 后再执行同步。",
			0, domain.ErrNotConfigured)
	}

	tt := normalizeTaskType(taskType)
	visMode := domain.NormalizeRepoVisibility(cfg.NewRepoVisibility)
	policy := normalizeOversizedPolicyInput(oversizedPolicy, cfg.OversizedAssetPolicy)
	opts := domain.SyncOptions{
		SyncCode:            tt == domain.TaskTypeCode || tt == domain.TaskTypeFull,
		SyncReleases:        tt == domain.TaskTypeRelease || tt == domain.TaskTypeFull,
		OversizedPolicy:     policy,
		SkipOversizedAssets: policy == domain.OversizedPolicySkip,
		NewRepoVisibility:   visMode,
		CreatePrivateRepo:   visMode == domain.RepoVisibilityPrivate,
	}

	sched := s.ensureScheduler()
	sched.Start(context.Background())
	task := sched.Enqueue(key, tt, opts)
	s.rt.emitLog(task.ID, key, "info", "syncer", fmt.Sprintf("已加入同步队列 (%s): %s", tt, task.ID))
	return task, nil
}

// SyncBatch enqueues sync tasks for multiple repositories.
func (s *SyncService) SyncBatch(repoKeys []string, taskType string, oversizedPolicy string) ([]domain.SyncTask, error) {
	seen := make(map[string]struct{}, len(repoKeys))
	created := make([]domain.SyncTask, 0, len(repoKeys))
	var firstErr error
	for _, raw := range repoKeys {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		task, err := s.SyncRepo(key, taskType, oversizedPolicy)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		created = append(created, task)
	}
	if len(created) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return created, nil
}

// SyncCodeRepo enqueues a code-only mirror task using configured defaults.
func (s *SyncService) SyncCodeRepo(repoKey string) (domain.SyncTask, error) {
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return domain.SyncTask{}, err
	}
	return s.SyncRepo(repoKey, string(domain.TaskTypeCode), string(cfg.OversizedAssetPolicy))
}

// SyncCodeBatch enqueues code-only mirror tasks for multiple repositories.
func (s *SyncService) SyncCodeBatch(repoKeys []string) ([]domain.SyncTask, error) {
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return nil, err
	}
	return s.SyncBatch(repoKeys, string(domain.TaskTypeCode), string(cfg.OversizedAssetPolicy))
}

// CancelTask immediately cancels a pending or running task (killing child git processes).
func (s *SyncService) CancelTask(taskID string) error {
	s.ensureScheduler().Cancel(taskID)
	return nil
}

// RetryTask resets a failed or cancelled task in place with incremented retry count and re-enqueues it.
func (s *SyncService) RetryTask(taskID string) (domain.SyncTask, error) {
	sched := s.ensureScheduler()
	sched.Start(context.Background())
	task, err := sched.Retry(taskID)
	if err != nil {
		return domain.SyncTask{}, err
	}
	s.rt.emitLog(task.ID, task.RepoKey, "info", "syncer", fmt.Sprintf("开始第 %d 次重试任务: %s", task.RetryCount, task.ID))
	return task, nil
}

// PauseQueue pauses dispatching of new tasks and pauses running tasks at checkpoints.
func (s *SyncService) PauseQueue() domain.QueueStateEvent {
	return s.ensureScheduler().Pause()
}

// ResumeQueue resumes dispatching and wakes paused tasks.
func (s *SyncService) ResumeQueue() domain.QueueStateEvent {
	return s.ensureScheduler().Resume()
}

// GetQueueState returns current pause and running/pending task counts.
func (s *SyncService) GetQueueState() domain.QueueStateEvent {
	return s.ensureScheduler().QueueState()
}

// ListTasks returns tracked tasks in reverse-chronological order (newest first).
func (s *SyncService) ListTasks() []domain.SyncTask {
	return s.ensureScheduler().ListTasks()
}

// ClearFinishedTasks removes succeeded, failed, and cancelled tasks.
func (s *SyncService) ClearFinishedTasks() []domain.SyncTask {
	return s.ensureScheduler().ClearFinished()
}

func (s *SyncService) executeTask(ctx context.Context, task domain.SyncTask, hooks syncer.TaskHooks) (syncer.TaskOutcome, error) {
	comp, err := s.rt.ensureComparator()
	if err != nil {
		return syncer.TaskOutcome{}, err
	}
	pair, ok := comp.GetPair(task.RepoKey)
	if !ok {
		return syncer.TaskOutcome{}, domain.NewAppError("repo_not_found",
			fmt.Sprintf("未找到仓库 %s", task.RepoKey),
			"请先刷新双边仓库列表后重试。",
			0, domain.ErrNotFound)
	}

	cfg, err := s.rt.loadConfig()
	if err != nil {
		return syncer.TaskOutcome{}, err
	}
	if domain.IsRepoExcluded(task.RepoKey, cfg.ExcludedRepos) {
		return syncer.TaskOutcome{}, domain.NewAppError("repo_excluded",
			fmt.Sprintf("仓库 %s 已被排除，无法同步", task.RepoKey),
			"如需同步该仓库，请前往「偏好设置 → 同步 → 排除仓库」中移除。",
			0, domain.ErrValidationFailed)
	}
	ghClient, ghConfigured, err := s.rt.buildGitHubClient()
	if err != nil {
		return syncer.TaskOutcome{}, err
	}
	if !ghConfigured {
		return syncer.TaskOutcome{}, domain.ErrNotConfigured
	}
	gtClient, gtConfigured, err := s.rt.buildGiteeClient()
	if err != nil {
		return syncer.TaskOutcome{}, err
	}
	if !gtConfigured {
		return syncer.TaskOutcome{}, domain.ErrNotConfigured
	}
	ghToken, err := s.rt.creds.GetToken(domain.PlatformGitHub)
	if err != nil {
		return syncer.TaskOutcome{}, err
	}
	gtToken, err := s.rt.creds.GetToken(domain.PlatformGitee)
	if err != nil {
		return syncer.TaskOutcome{}, err
	}

	var outcome syncer.TaskOutcome

	// Phase 1: Code & Tags mirror sync (when requested).
	if task.Options.SyncCode {
		if err := hooks.WaitIfPaused(ctx); err != nil {
			return outcome, domain.ErrCancelled
		}
		fallbackOwner := ""
		if pair.Gitee != nil {
			fallbackOwner = pair.Gitee.Owner
		} else if pair.Mapping != nil {
			fallbackOwner = pair.Mapping.GiteeOwner
		}
		giteeUser := s.rt.resolveGiteeUsername(ctx, gtClient, fallbackOwner)

		scale := 1.0
		if task.Options.SyncReleases {
			scale = 0.5
		}
		cs := s.rt.buildCodeSyncer(cfg, gtClient)
		updatedPair, syncErr := cs.SyncRepoCode(ctx, syncer.CodeSyncParams{
			TaskID:        task.ID,
			Pair:          pair,
			Options:       task.Options,
			Transport:     cfg.GitTransport,
			GitHubProxy:   cfg.GitHubProxy,
			GiteeProxy:    cfg.GiteeProxy,
			GitHubToken:   ghToken,
			GiteeUsername: giteeUser,
			GiteeToken:    gtToken,
			OnStage: func(stage string, progress float64, msg string) {
				hooks.Update(func(t *domain.SyncTask) {
					t.Stage = stage
					t.Progress = progress * scale
					t.SpeedBps = 0
					t.Message = msg
				})
			},
		})
		if syncErr != nil {
			// Persist newly created or auto-recovered Gitee repo even if a later step (e.g. preflight/push) failed.
			if updatedPair.Gitee != nil {
				comp.AttachGiteeRepo(task.RepoKey, *updatedPair.Gitee)
			}
			if errors.Is(syncErr, domain.ErrFileTooLarge) && updatedPair.Preflight != nil {
				comp.UpdateGitPreflight(task.RepoKey, updatedPair.Preflight.OversizedBlobs)
			}
			s.rt.emitLog(task.ID, task.RepoKey, levelForErr(syncErr), "syncer", syncErr.Error())
			return outcome, syncErr
		}
		pair = updatedPair
		if pair.Gitee != nil {
			comp.AttachGiteeRepo(task.RepoKey, *pair.Gitee)
		}
		outcome.Message = "代码与标签镜像同步完成"
	}

	// Phase 2: Chronological Release & streaming asset sync (when requested).
	if task.Options.SyncReleases {
		if err := hooks.WaitIfPaused(ctx); err != nil {
			return outcome, domain.ErrCancelled
		}
		base := 0.0
		scale := 1.0
		if task.Options.SyncCode {
			base = 50.0
			scale = 0.5
		}
		rs := s.rt.buildReleaseSyncer(cfg, ghClient, gtClient)
		relRes, relErr := rs.SyncRepoReleases(ctx, syncer.ReleaseSyncParams{
			TaskID:          task.ID,
			Pair:            pair,
			Options:         task.Options,
			DownloadThreads: cfg.DownloadThreads,
			WaitIfPaused:    hooks.WaitIfPaused,
			OnProgress: func(stage string, progress float64, speedBps int64, currentItem, msg string) {
				hooks.Update(func(t *domain.SyncTask) {
					t.Stage = stage
					t.Progress = base + progress*scale
					t.SpeedBps = speedBps
					t.CurrentItem = currentItem
					t.Message = msg
				})
			},
		})
		if relErr != nil {
			s.rt.emitLog(task.ID, task.RepoKey, levelForErr(relErr), "syncer", relErr.Error())
			return outcome, relErr
		}
		outcome.SkippedAssets = relRes.SkippedAssets
		relSummary := fmt.Sprintf("新建 %d 个 Release，上传 %d 个附件", relRes.CreatedReleases, relRes.UploadedAssets)
		if len(relRes.SkippedAssets) > 0 {
			relSummary += fmt.Sprintf("，跳过 %d 个超限附件", len(relRes.SkippedAssets))
		}
		if task.Options.SyncCode {
			outcome.Message = "代码与 Release 同步完成：" + relSummary
		} else {
			outcome.Message = "Release 同步完成：" + relSummary
		}
	}

	if _, refreshErr := comp.RefreshRepoDetail(ctx, task.RepoKey); refreshErr != nil && ctx.Err() == nil {
		s.rt.emitLog(task.ID, task.RepoKey, "warn", "syncer", fmt.Sprintf("同步已完成，但刷新仓库详情失败: %v", refreshErr))
	}
	return outcome, nil
}

func normalizeOversizedPolicyInput(raw string, fallback domain.OversizedAssetPolicy) domain.OversizedAssetPolicy {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(domain.OversizedPolicySkip):
		return domain.OversizedPolicySkip
	case string(domain.OversizedPolicySplit):
		return domain.OversizedPolicySplit
	case string(domain.OversizedPolicyBlock):
		return domain.OversizedPolicyBlock
	default:
		return domain.NormalizeOversizedAssetPolicy(fallback)
	}
}

func normalizeTaskType(raw string) domain.TaskType {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(domain.TaskTypeCode):
		return domain.TaskTypeCode
	case string(domain.TaskTypeRelease):
		return domain.TaskTypeRelease
	default:
		return domain.TaskTypeFull
	}
}

func levelForErr(err error) string {
	if errors.Is(err, domain.ErrCancelled) || errors.Is(err, context.Canceled) {
		return "warn"
	}
	return "error"
}
