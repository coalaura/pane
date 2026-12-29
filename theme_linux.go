package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
)

func firstWindowEvent(next func() event.Event) event.Event {
	wayland := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("WAYLAND_SOCKET") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland"
	previous, present := os.LookupEnv("XCURSOR_SIZE")

	if !wayland || previous != "" {
		return next()
	}

	// Gio loads the Wayland cursor theme on the first Event call and applies
	// the output scale itself. Restore the environment before SDL starts.
	err := os.Setenv("XCURSOR_SIZE", desktopCursorSize())
	if err != nil {
		return next()
	}

	if present {
		defer os.Setenv("XCURSOR_SIZE", previous)
	} else {
		defer os.Unsetenv("XCURSOR_SIZE")
	}

	return next()
}

// The compositor controls native title bar styling.
func styleWindow(app.ViewEvent) {}

func desktopCursorSize() string {
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()

	output, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "cursor-size").Output()
	if err == nil {
		size, err := strconv.Atoi(string(bytes.TrimSpace(output)))
		if err == nil && size > 0 {
			return strconv.Itoa(size)
		}
	}

	return "24"
}
