package main

import (
	"os"
	"path/filepath"
	"testing"

	"gioui.org/app"
	"gioui.org/io/event"
)

func TestLauncherCursorSize(test *testing.T) {
	dir := test.TempDir()

	test.Setenv("PATH", dir)
	test.Setenv("WAYLAND_DISPLAY", "wayland-0")
	test.Setenv("WAYLAND_SOCKET", "")
	test.Setenv("XDG_SESSION_TYPE", "wayland")
	test.Setenv("XCURSOR_SIZE", "")

	check := func(want string) {
		test.Helper()

		before, present := os.LookupEnv("XCURSOR_SIZE")

		first := firstWindowEvent(func() event.Event {
			got := os.Getenv("XCURSOR_SIZE")
			if got != want {
				test.Fatalf("cursor size during window creation = %q, want %q", got, want)
			}

			return app.FrameEvent{}
		})

		if _, ok := first.(app.FrameEvent); !ok {
			test.Fatal("lost the first window event")
		}

		after, exists := os.LookupEnv("XCURSOR_SIZE")
		if after != before || exists != present {
			test.Fatal("window creation changed XCURSOR_SIZE")
		}
	}

	check("24")

	err := os.Unsetenv("XCURSOR_SIZE")
	if err != nil {
		test.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(dir, "gsettings"), []byte("#!/bin/sh\necho 18\n"), 0o700)
	if err != nil {
		test.Fatal(err)
	}

	check("18")

	test.Setenv("XCURSOR_SIZE", "48")
	check("48")

	test.Setenv("XCURSOR_SIZE", "")
	test.Setenv("WAYLAND_DISPLAY", "")
	test.Setenv("XDG_SESSION_TYPE", "x11")
	check("")
}
