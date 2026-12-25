package service

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// WailsEventSink adapts Wails v3 app.Event.Emit to syncer.EventSink.
type WailsEventSink struct {
	app *application.App
}

// NewWailsEventSink creates an EventSink backed by the given Wails v3 App.
func NewWailsEventSink(app *application.App) *WailsEventSink {
	return &WailsEventSink{app: app}
}

func (s *WailsEventSink) Emit(name string, payload any) {
	if s == nil || s.app == nil {
		return
	}
	s.app.Event.Emit(name, payload)
}
