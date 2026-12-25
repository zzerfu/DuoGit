package syncer

// Namespaced Wails event names shared between Go and React.
const (
	EventReposLoaded = "sync:repos_loaded"
	EventRepoUpdated = "sync:repo_updated"
	EventTaskUpdated = "sync:task_updated"
	EventLog         = "sync:log"
	EventQueueState  = "sync:queue_state"
)

// EventSink abstracts real-time event emission so syncer stays decoupled from Wails.
type EventSink interface {
	Emit(name string, payload any)
}

// NoopEventSink discards all emitted events (useful for CLI or unit tests).
type NoopEventSink struct{}

func (NoopEventSink) Emit(string, any) {}
