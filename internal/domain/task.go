package domain

// TaskType identifies what synchronization work a task performs.
type TaskType string

const (
	TaskTypeCode    TaskType = "code"
	TaskTypeRelease TaskType = "release"
	TaskTypeFull    TaskType = "full"
)

// TaskState represents the lifecycle state of a SyncTask.
type TaskState string

const (
	TaskPending   TaskState = "pending"
	TaskRunning   TaskState = "running"
	TaskPaused    TaskState = "paused"
	TaskSucceeded TaskState = "succeeded"
	TaskFailed    TaskState = "failed"
	TaskCancelled TaskState = "cancelled"
)

// SyncOptions controls how a sync task behaves.
type SyncOptions struct {
	SyncCode            bool                 `json:"syncCode"`
	SyncReleases        bool                 `json:"syncReleases"`
	OversizedPolicy     OversizedAssetPolicy `json:"oversizedPolicy"`
	SkipOversizedAssets bool                 `json:"skipOversizedAssets"`
	NewRepoVisibility   RepoVisibilityMode   `json:"newRepoVisibility"`
	CreatePrivateRepo   bool                 `json:"createPrivateRepo"`
}

// SyncTask tracks progress and outcome for a single repository sync job.
type SyncTask struct {
	ID            string      `json:"id"`
	RepoKey       string      `json:"repoKey"`
	Type          TaskType    `json:"type"`
	State         TaskState   `json:"state"`
	Stage         string      `json:"stage"`
	Progress      float64     `json:"progress"`
	SpeedBps      int64       `json:"speedBps"`
	CurrentItem   string      `json:"currentItem"`
	Message       string      `json:"message"`
	Error         string      `json:"error,omitempty"`
	ErrorHint     string      `json:"errorHint,omitempty"`
	SkippedAssets []string    `json:"skippedAssets,omitempty"`
	Options       SyncOptions `json:"options"`
	RetryCount    int         `json:"retryCount"`
	CreatedAt     string      `json:"createdAt"`
	StartedAt     string      `json:"startedAt,omitempty"`
	FinishedAt    string      `json:"finishedAt,omitempty"`
}

// TaskProgressEvent is emitted via Wails events when a task updates.
type TaskProgressEvent struct {
	Task SyncTask `json:"task"`
}

// LogEvent is emitted via Wails events for real-time terminal-style logs.
type LogEvent struct {
	TaskID    string `json:"taskId"`
	RepoKey   string `json:"repoKey"`
	Level     string `json:"level"`
	Source    string `json:"source"`
	Line      string `json:"line"`
	Timestamp string `json:"timestamp"`
}

// QueueStateEvent summarizes global scheduler pause and concurrency counts.
type QueueStateEvent struct {
	Paused       bool `json:"paused"`
	RunningCount int  `json:"runningCount"`
	PendingCount int  `json:"pendingCount"`
}
