package syncer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"duogit/internal/domain"
)

const defaultMaxTrackedTasks = 200

// TaskOutcome carries completion details returned by a TaskExecutor.
type TaskOutcome struct {
	Message       string
	SkippedAssets []string
}

// TaskHooks gives an executing task safe state update and pause-wait callbacks.
type TaskHooks struct {
	Update       func(mutate func(t *domain.SyncTask))
	WaitIfPaused func(ctx context.Context) error
}

// TaskExecutor executes a single SyncTask under a task-scoped context.
type TaskExecutor func(ctx context.Context, task domain.SyncTask, hooks TaskHooks) (TaskOutcome, error)

// Scheduler manages a bounded worker queue with per-task cancellation,
// global pause/resume, and failed/cancelled task retry.
type Scheduler struct {
	sink       EventSink
	executor   TaskExecutor
	maxWorkers int

	mu       sync.Mutex
	baseCtx  context.Context
	started  bool
	stopped  bool
	paused   bool
	resumeCh chan struct{}
	notifyCh chan struct{}
	tasks    map[string]domain.SyncTask
	order    []string
	queue    []string
	cancels  map[string]context.CancelFunc
	running  int
	wg       sync.WaitGroup
}

// NewScheduler creates a bounded Scheduler. Inner Git and Gitee write semaphores
// further cap each resource independently to <= 2.
func NewScheduler(maxWorkers int, sink EventSink, executor TaskExecutor) *Scheduler {
	if maxWorkers <= 0 {
		maxWorkers = 4
	}
	if sink == nil {
		sink = NoopEventSink{}
	}
	return &Scheduler{
		sink:       sink,
		executor:   executor,
		maxWorkers: maxWorkers,
		resumeCh:   make(chan struct{}),
		notifyCh:   make(chan struct{}, 1),
		tasks:      make(map[string]domain.SyncTask),
		cancels:    make(map[string]context.CancelFunc),
	}
}

// Start launches the background dispatch loop bound to ctx.
func (s *Scheduler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.baseCtx = ctx
	s.started = true
	s.stopped = false
	s.mu.Unlock()

	s.wg.Add(1)
	go s.dispatchLoop()
}

// Shutdown cancels all running/pending tasks and waits for workers to exit.
func (s *Scheduler) Shutdown() {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	cancels := make([]context.CancelFunc, 0, len(s.cancels))
	for _, fn := range s.cancels {
		if fn != nil {
			cancels = append(cancels, fn)
		}
	}
	s.cancels = make(map[string]context.CancelFunc)
	if s.paused {
		s.paused = false
		close(s.resumeCh)
		s.resumeCh = make(chan struct{})
	}
	s.mu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	s.signal()
	s.wg.Wait()
}

// Enqueue adds a new task to the bounded queue and emits EventTaskUpdated + EventQueueState.
func (s *Scheduler) Enqueue(repoKey string, taskType domain.TaskType, opts domain.SyncOptions) domain.SyncTask {
	return s.enqueueWithRetry(repoKey, taskType, opts, 0)
}

func (s *Scheduler) enqueueWithRetry(repoKey string, taskType domain.TaskType, opts domain.SyncOptions, retryCount int) domain.SyncTask {
	id := newTaskID()
	task := domain.SyncTask{
		ID:         id,
		RepoKey:    repoKey,
		Type:       taskType,
		State:      domain.TaskPending,
		Stage:      "init",
		Progress:   0,
		Message:    "排队等待中...",
		Options:    opts,
		RetryCount: retryCount,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}

	s.mu.Lock()
	s.tasks[id] = task
	s.order = append([]string{id}, s.order...)
	s.queue = append(s.queue, id)
	s.pruneOldTasksLocked()
	qState := s.queueStateLocked()
	s.mu.Unlock()

	s.sink.Emit(EventTaskUpdated, domain.TaskProgressEvent{Task: task})
	s.sink.Emit(EventQueueState, qState)
	s.signal()
	return task
}

// Cancel immediately cancels a pending or running task.
func (s *Scheduler) Cancel(taskID string) bool {
	s.mu.Lock()
	task, ok := s.tasks[taskID]
	if !ok {
		s.mu.Unlock()
		return false
	}
	cancel := s.cancels[taskID]
	if cancel != nil {
		delete(s.cancels, taskID)
		s.mu.Unlock()
		cancel()
		return true
	}

	// Task is still pending in queue -> remove and mark cancelled right away.
	if task.State == domain.TaskPending {
		s.removeFromQueueLocked(taskID)
		task.State = domain.TaskCancelled
		task.Stage = "cancelled"
		task.Message = "已取消"
		task.Error = ""
		task.ErrorHint = ""
		task.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		s.tasks[taskID] = task
		qState := s.queueStateLocked()
		s.mu.Unlock()
		s.sink.Emit(EventTaskUpdated, domain.TaskProgressEvent{Task: task})
		s.sink.Emit(EventQueueState, qState)
		return true
	}

	s.mu.Unlock()
	return false
}

// Retry resets a failed or cancelled task in place (keeping its ID and list position),
// clears its previous progress/error state, increments RetryCount, and re-enqueues it.
func (s *Scheduler) Retry(taskID string) (domain.SyncTask, error) {
	s.mu.Lock()
	prev, ok := s.tasks[taskID]
	if !ok {
		s.mu.Unlock()
		return domain.SyncTask{}, domain.NewAppError("task_not_found", "未找到对应任务", "该任务可能已被清理。", 0, domain.ErrNotFound)
	}
	if prev.State != domain.TaskFailed && prev.State != domain.TaskCancelled {
		s.mu.Unlock()
		return domain.SyncTask{}, domain.NewAppError("task_not_retryable",
			fmt.Sprintf("当前任务状态 (%s) 不可重试", prev.State),
			"仅支持重试失败或已取消的任务。",
			0, domain.ErrValidationFailed)
	}

	prev.RetryCount++
	prev.State = domain.TaskPending
	prev.Stage = "init"
	prev.Progress = 0
	prev.SpeedBps = 0
	prev.CurrentItem = ""
	prev.Message = fmt.Sprintf("第 %d 次重试，排队等待中...", prev.RetryCount)
	prev.Error = ""
	prev.ErrorHint = ""
	prev.SkippedAssets = nil
	prev.StartedAt = ""
	prev.FinishedAt = ""

	s.tasks[taskID] = prev
	s.removeFromQueueLocked(taskID)
	s.queue = append(s.queue, taskID)
	qState := s.queueStateLocked()
	s.mu.Unlock()

	s.sink.Emit(EventTaskUpdated, domain.TaskProgressEvent{Task: prev})
	s.sink.Emit(EventQueueState, qState)
	s.signal()
	return prev, nil
}

// Pause freezes dispatching of pending tasks and pauses active tasks at their next checkpoint.
func (s *Scheduler) Pause() domain.QueueStateEvent {
	s.mu.Lock()
	if !s.paused {
		s.paused = true
		s.resumeCh = make(chan struct{})
	}
	st := s.queueStateLocked()
	s.mu.Unlock()
	s.sink.Emit(EventQueueState, st)
	return st
}

// Resume unfreezes dispatching and wakes all paused tasks.
func (s *Scheduler) Resume() domain.QueueStateEvent {
	s.mu.Lock()
	if s.paused {
		s.paused = false
		close(s.resumeCh)
		s.resumeCh = make(chan struct{})
	}
	st := s.queueStateLocked()
	s.mu.Unlock()
	s.sink.Emit(EventQueueState, st)
	s.signal()
	return st
}

// QueueState returns a snapshot of current queue pause and count metrics.
func (s *Scheduler) QueueState() domain.QueueStateEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queueStateLocked()
}

// ListTasks returns tracked tasks newest-first.
func (s *Scheduler) ListTasks() []domain.SyncTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.SyncTask, 0, len(s.order))
	for _, id := range s.order {
		if t, ok := s.tasks[id]; ok {
			out = append(out, t)
		}
	}
	return out
}

// ClearFinished removes succeeded, failed, and cancelled tasks.
func (s *Scheduler) ClearFinished() []domain.SyncTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	nextOrder := make([]string, 0, len(s.order))
	for _, id := range s.order {
		t, ok := s.tasks[id]
		if !ok {
			continue
		}
		if t.State == domain.TaskPending || t.State == domain.TaskRunning || t.State == domain.TaskPaused {
			nextOrder = append(nextOrder, id)
		} else {
			delete(s.tasks, id)
		}
	}
	s.order = nextOrder
	out := make([]domain.SyncTask, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.tasks[id])
	}
	return out
}

func (s *Scheduler) waitIfPaused(ctx context.Context, taskID string) error {
	for {
		s.mu.Lock()
		if !s.paused {
			s.mu.Unlock()
			return ctx.Err()
		}
		ch := s.resumeCh
		if t, ok := s.tasks[taskID]; ok && t.State == domain.TaskRunning {
			t.State = domain.TaskPaused
			t.Message = "队列已暂停"
			t.SpeedBps = 0
			s.tasks[taskID] = t
			s.mu.Unlock()
			s.sink.Emit(EventTaskUpdated, domain.TaskProgressEvent{Task: t})
		} else {
			s.mu.Unlock()
		}

		select {
		case <-ch:
			s.updateTask(taskID, func(t *domain.SyncTask) {
				if t.State == domain.TaskPaused {
					t.State = domain.TaskRunning
					t.Message = "继续执行..."
				}
			})
		case <-ctx.Done():
			return domain.ErrCancelled
		}
	}
}

func (s *Scheduler) dispatchLoop() {
	defer s.wg.Done()
	for {
		s.mu.Lock()
		for !s.stopped && !s.paused && s.running < s.maxWorkers && len(s.queue) > 0 {
			id := s.queue[0]
			s.queue = s.queue[1:]
			task, ok := s.tasks[id]
			if !ok || task.State != domain.TaskPending {
				continue
			}

			parent := s.baseCtx
			if parent == nil {
				parent = context.Background()
			}
			taskCtx, cancel := context.WithCancel(parent)
			s.cancels[id] = cancel
			s.running++
			task.State = domain.TaskRunning
			task.StartedAt = time.Now().UTC().Format(time.RFC3339)
			task.Progress = 2
			task.Message = "开始执行..."
			s.tasks[id] = task
			qState := s.queueStateLocked()

			s.sink.Emit(EventTaskUpdated, domain.TaskProgressEvent{Task: task})
			s.sink.Emit(EventQueueState, qState)

			s.wg.Add(1)
			go s.runTask(taskCtx, cancel, task)
		}
		stopped := s.stopped
		s.mu.Unlock()

		if stopped {
			return
		}

		select {
		case <-s.notifyCh:
		}
	}
}

func (s *Scheduler) runTask(ctx context.Context, cancel context.CancelFunc, task domain.SyncTask) {
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.cancels, task.ID)
		s.running--
		qState := s.queueStateLocked()
		s.mu.Unlock()
		s.sink.Emit(EventQueueState, qState)
		s.signal()
		s.wg.Done()
	}()

	hooks := TaskHooks{
		Update: func(mutate func(t *domain.SyncTask)) {
			s.updateTask(task.ID, mutate)
		},
		WaitIfPaused: func(waitCtx context.Context) error {
			return s.waitIfPaused(waitCtx, task.ID)
		},
	}

	outcome, err := s.executor(ctx, task, hooks)
	finishedAt := time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		if errors.Is(err, domain.ErrCancelled) || errors.Is(ctx.Err(), context.Canceled) {
			s.updateTask(task.ID, func(t *domain.SyncTask) {
				t.State = domain.TaskCancelled
				t.Stage = "cancelled"
				t.SpeedBps = 0
				t.CurrentItem = ""
				t.Message = "已取消"
				t.Error = ""
				t.ErrorHint = ""
				t.FinishedAt = finishedAt
			})
			return
		}
		hint := domain.UserHintOf(err)
		s.updateTask(task.ID, func(t *domain.SyncTask) {
			t.State = domain.TaskFailed
			t.Stage = "failed"
			t.SpeedBps = 0
			t.Message = "同步失败"
			t.Error = err.Error()
			t.ErrorHint = hint
			t.FinishedAt = finishedAt
		})
		return
	}

	msg := outcome.Message
	if msg == "" {
		msg = "同步完成"
	}
	s.updateTask(task.ID, func(t *domain.SyncTask) {
		t.State = domain.TaskSucceeded
		t.Stage = "done"
		t.Progress = 100
		t.SpeedBps = 0
		t.CurrentItem = ""
		t.Message = msg
		t.SkippedAssets = outcome.SkippedAssets
		t.FinishedAt = finishedAt
	})
}

func (s *Scheduler) updateTask(taskID string, mutate func(t *domain.SyncTask)) {
	s.mu.Lock()
	t, ok := s.tasks[taskID]
	if !ok {
		s.mu.Unlock()
		return
	}
	mutate(&t)
	s.tasks[taskID] = t
	s.mu.Unlock()
	s.sink.Emit(EventTaskUpdated, domain.TaskProgressEvent{Task: t})
}

func (s *Scheduler) removeFromQueueLocked(taskID string) {
	next := make([]string, 0, len(s.queue))
	for _, id := range s.queue {
		if id != taskID {
			next = append(next, id)
		}
	}
	s.queue = next
}

func (s *Scheduler) queueStateLocked() domain.QueueStateEvent {
	return domain.QueueStateEvent{
		Paused:       s.paused,
		RunningCount: s.running,
		PendingCount: len(s.queue),
	}
}

func (s *Scheduler) pruneOldTasksLocked() {
	if len(s.order) <= defaultMaxTrackedTasks {
		return
	}
	kept := make([]string, 0, defaultMaxTrackedTasks)
	for _, id := range s.order {
		if len(kept) < defaultMaxTrackedTasks {
			kept = append(kept, id)
			continue
		}
		t, ok := s.tasks[id]
		if ok && (t.State == domain.TaskPending || t.State == domain.TaskRunning || t.State == domain.TaskPaused) {
			kept = append(kept, id)
		} else {
			delete(s.tasks, id)
		}
	}
	s.order = kept
}

func (s *Scheduler) signal() {
	select {
	case s.notifyCh <- struct{}{}:
	default:
	}
}

func newTaskID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "task-" + hex.EncodeToString(b[:])
}
