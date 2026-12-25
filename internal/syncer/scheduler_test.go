package syncer

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"duogit/internal/domain"
)

func waitForTaskState(t *testing.T, s *Scheduler, id string, want domain.TaskState) domain.SyncTask {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, tk := range s.ListTasks() {
			if tk.ID == id && tk.State == want {
				return tk
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for task %s to reach %s", id, want)
	return domain.SyncTask{}
}

func TestScheduler_PauseResumeCancelRetry(t *testing.T) {
	var attempts atomic.Int32
	started := make(chan string, 10)

	sched := NewScheduler(2, NoopEventSink{}, func(ctx context.Context, task domain.SyncTask, hooks TaskHooks) (TaskOutcome, error) {
		started <- task.ID
		if task.RepoKey == "alice/fail-once" {
			if attempts.Add(1) == 1 {
				return TaskOutcome{}, errors.New("temporary failure")
			}
			return TaskOutcome{Message: "ok on retry"}, nil
		}
		if task.RepoKey == "alice/hang" {
			<-ctx.Done()
			return TaskOutcome{}, domain.ErrCancelled
		}
		if err := hooks.WaitIfPaused(ctx); err != nil {
			return TaskOutcome{}, err
		}
		return TaskOutcome{Message: "done"}, nil
	})
	sched.Start(context.Background())
	defer sched.Shutdown()

	// Pause queue -> pending task stays pending until Resume.
	st := sched.Pause()
	if !st.Paused {
		t.Fatalf("expected queue paused")
	}
	pausedTask := sched.Enqueue("alice/paused", domain.TaskTypeFull, domain.SyncOptions{})
	time.Sleep(40 * time.Millisecond)
	if tk := sched.ListTasks()[0]; tk.State != domain.TaskPending {
		t.Fatalf("expected pending while paused, got %s", tk.State)
	}

	sched.Resume()
	waitForTaskState(t, sched, pausedTask.ID, domain.TaskSucceeded)

	// Cancel a running task cleanly.
	hang := sched.Enqueue("alice/hang", domain.TaskTypeCode, domain.SyncOptions{})
	<-started
	if !sched.Cancel(hang.ID) {
		t.Fatalf("expected Cancel to return true")
	}
	waitForTaskState(t, sched, hang.ID, domain.TaskCancelled)

	// Fail once then Retry -> overwrites original failed task in place with RetryCount=1.
	flaky := sched.Enqueue("alice/fail-once", domain.TaskTypeRelease, domain.SyncOptions{})
	failedSnap := waitForTaskState(t, sched, flaky.ID, domain.TaskFailed)
	if failedSnap.Error == "" {
		t.Fatalf("expected error message on failed task")
	}
	taskCountBeforeRetry := len(sched.ListTasks())

	retried, err := sched.Retry(flaky.ID)
	if err != nil {
		t.Fatalf("Retry failed: %v", err)
	}
	if retried.ID != flaky.ID {
		t.Fatalf("expected in-place retry to keep task ID %s, got %s", flaky.ID, retried.ID)
	}
	if retried.RetryCount != 1 {
		t.Fatalf("expected RetryCount=1, got %d", retried.RetryCount)
	}
	if retried.Error != "" || retried.Progress != 0 {
		t.Fatalf("expected error and progress reset on retry, got err=%q progress=%v", retried.Error, retried.Progress)
	}
	if gotCount := len(sched.ListTasks()); gotCount != taskCountBeforeRetry {
		t.Fatalf("expected retry not to add new task row: before=%d after=%d", taskCountBeforeRetry, gotCount)
	}
	doneSnap := waitForTaskState(t, sched, retried.ID, domain.TaskSucceeded)
	if doneSnap.Progress != 100 || doneSnap.RetryCount != 1 {
		t.Fatalf("expected retried task to finish at 100%% with RetryCount=1, got %+v", doneSnap)
	}
}
