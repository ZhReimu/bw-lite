//go:build !windows

package app

import "gioui.org/io/event"

func (a *App) handlePlatformEvent(event.Event) {}

func (a *App) showPlatformWindow() bool { return false }

func (a *App) hidePlatformWindow() bool { return false }
