//go:build !windows

package main

import (
	"duogit/internal/domain"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func configurePlatformWindow(_ *application.WebviewWindowOptions, _ domain.ThemeMode) {}
