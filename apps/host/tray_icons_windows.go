//go:build windows

package main

import (
	"errors"
	"fmt"
	"winone/internal/branding"

	"fyne.io/systray"
	"golang.org/x/sys/windows/registry"
)

type trayTemplateIcon interface {
	SetTemplateIconPNG([]byte) error
}

// Reuse the Host's existing refresh tick. Only a resolved theme change replaces
// the notification icon, so system appearance changes do not create new timers.
func updateTrayLogo(theme string, previous *string) error {
	dark := theme == "dark"
	if theme != "dark" && theme != "light" {
		key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		if err == nil {
			value, _, readErr := key.GetIntegerValue("AppsUseLightTheme")
			key.Close()
			if readErr != nil && !errors.Is(readErr, registry.ErrNotExist) {
				return readErr
			}
			dark = readErr == nil && value == 0
		}
	}
	resolved := "light"
	if dark {
		resolved = "dark"
	}
	if *previous != resolved {
		systray.SetIcon(branding.IconForTheme(dark))
		*previous = resolved
	}
	return nil
}

// Reuse the native menu's owned PNG lifetime and theme snapshot. An icon
// failure is reported without removing either indispensable menu action.
func setTrayMenuIcons(open, quit trayTemplateIcon) error {
	var failures []error
	for _, item := range []struct {
		view trayTemplateIcon
		name string
		data []byte
	}{{open, "打开 WinOne", branding.TrayOpenIcon}, {quit, "退出 WinOne", branding.TrayExitIcon}} {
		if err := item.view.SetTemplateIconPNG(item.data); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", item.name, err))
		}
	}
	return errors.Join(failures...)
}
