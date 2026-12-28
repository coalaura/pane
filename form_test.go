package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestLauncherClicks(t *testing.T) {
	u := newLauncher(t.TempDir())
	u.hosts = []string{"example", "lab"}

	var (
		ops    op.Ops
		router input.Router
	)

	draw := func() {
		ops.Reset()

		g := gl.Context{
			Constraints: gl.Exact(image.Pt(850, 710)),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Now:         time.Now(),
			Ops:         &ops,
			Source:      router.Source(),
		}

		u.layout(g)

		router.Frame(&ops)
	}

	click := func(x, y float32) {
		position := f32.Pt(x, y)

		move := pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: position}
		press := pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: position, Buttons: pointer.ButtonPrimary}
		release := pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: position}

		router.Queue(move, press, release)

		draw()
		draw()
	}

	draw()

	click(680, 196)

	if !u.ssh {
		t.Fatal("SSH toggle")
	}

	click(800, 270)

	if !u.showHosts {
		t.Fatal("SSH dropdown")
	}

	click(300, 306)

	if u.host.Text() != "example" || u.showHosts {
		t.Fatalf("alias %q", u.host.Text())
	}

	click(735, 363)

	if u.mode != 2 {
		t.Fatal("crop selector")
	}

	click(530, 366)

	if u.mode != 1 {
		t.Fatal("select on connect")
	}

	click(775, 43)

	if u.failure || u.original != "example" {
		t.Fatal("save", u.status)
	}

	click(100, 96)

	if u.original != "" || u.ssh {
		t.Fatal("new profile")
	}

	click(65, 195)

	if u.original != "example" || !u.ssh {
		t.Fatal("restore")
	}
}
