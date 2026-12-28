//go:build windows

package main

import (
	"duogit/internal/domain"
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows/registry"
)

func configurePlatformWindow(opts *application.WebviewWindowOptions, themeMode domain.ThemeMode) {
	opts.Frameless = true

	winTheme := application.SystemDefault
	dark := isWindowsDarkMode()
	switch domain.NormalizeThemeMode(themeMode) {
	case domain.ThemeLight:
		winTheme = application.Light
		dark = false
	case domain.ThemeDark:
		winTheme = application.Dark
		dark = true
	}

	opts.Windows = application.WindowsWindow{
		Theme:       winTheme,
		DisableMenu: true,
	}
	if dark {
		// Match --bg-app (#121316) to avoid white startup flash or 1px frameless bottom seam.
		opts.BackgroundColour = application.NewRGB(0x12, 0x13, 0x16)
	} else {
		// Match --bg-app (#f3f4f6) in light mode.
		opts.BackgroundColour = application.NewRGB(0xf3, 0xf4, 0xf6)
	}
}

func isWindowsDarkMode() bool {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return false
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false
	}
	return val == 0
}
