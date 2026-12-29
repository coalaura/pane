package main

import (
	"image"
	"io"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

func TestLauncherClicks(test *testing.T) {
	launcher := newLauncher(test.TempDir())
	launcher.hosts = []string{"example", "lab"}

	var (
		ops    op.Ops
		router input.Router
	)

	draw := func() {
		ops.Reset()

		ctx := gl.Context{
			Constraints: gl.Exact(image.Pt(900, 650)),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Now:         time.Now(),
			Ops:         &ops,
			Source:      router.Source(),
		}

		launcher.layout(ctx)

		router.Frame(&ops)
	}

	click := func(left, top float32) {
		position := f32.Pt(left, top)

		move := pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: position}
		press := pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: position, Buttons: pointer.ButtonPrimary}
		release := pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: position}

		router.Queue(move, press, release)

		draw()
		draw()
	}

	draw()

	click(680, 253)

	if !launcher.ssh {
		test.Fatal("SSH toggle")
	}

	click(849, 332)

	if !launcher.showHosts {
		test.Fatal("SSH dropdown")
	}

	click(300, 366)

	if launcher.host.Text() != "example" || launcher.showHosts {
		test.Fatalf("alias %q", launcher.host.Text())
	}

	click(411, 98)
	click(735, 182)

	if launcher.mode != 2 {
		test.Fatal("crop selector")
	}

	click(530, 182)

	if launcher.mode != 1 {
		test.Fatal("select on connect")
	}

	click(694, 615)

	if launcher.failure || launcher.original != "example" {
		test.Fatal("save", launcher.status)
	}

	click(100, 140)

	if launcher.original != "" || launcher.ssh {
		test.Fatal("new profile")
	}

	click(65, 235)

	if launcher.original != "example" || !launcher.ssh {
		test.Fatal("restore")
	}

	launcher.target.Desktop = &desktopLayout{6000, 2520, []string{"3440x1440+0+1080", "2560x1080+432+0", "2560x1080+3440+1320"}}
	click(411, 98)
	click(490, 410)

	check := func(want string) {
		test.Helper()

		draft, err := launcher.profile()
		if err != nil || draft.Crop != want {
			test.Fatalf("got %q (%v), want %q", draft.Crop, err, want)
		}
	}

	check("3440x1440+0+1080")
	click(656, 424)
	check("2560x1080+3440+1320")
	click(477, 344)
	check("2560x1080+432+0")

	drag := func(startX, startY, dx, dy float32) {
		start := f32.Pt(startX, startY)
		end := f32.Pt(startX+dx, startY+dy)
		router.Queue(pointer.Event{Kind: pointer.Move, Position: start}, pointer.Event{Kind: pointer.Press, Position: start, Buttons: pointer.ButtonPrimary})
		draw()
		router.Queue(pointer.Event{Kind: pointer.Move, Position: end, Buttons: pointer.ButtonPrimary})
		draw()
		router.Queue(pointer.Event{Kind: pointer.Release, Position: end})
		draw()
		draw()
	}

	drag(480, 350, -50, 0)
	check("2560x1080+0+0")
	drag(386, 310, 30, 30)
	check("2043x562+517+518")
	click(423, 535)
	click(420, 497)

	if launcher.cursor != 2 || launcher.cursorOpen {
		test.Fatal("cursor menu")
	}

	click(699, 614)

	saved, err := loadSettings(launcher.path)
	if err != nil || len(saved.Profiles) != 1 || len(saved.Profiles[0].Desktop.screens()) != 3 {
		test.Fatal("saved layout", err)
	}

	click(680, 142)

	router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader("1920x1080+0+0\n"))
	}})

	draw()
	check("1920x1080+0+0")
	router.Queue(key.Event{Name: "3", Modifiers: key.ModCtrl, State: key.Press})
	draw()

	if launcher.tab != advancedTab {
		test.Fatal("tab shortcut")
	}

	launcher.host.SetText("other")

	if launcher.desktop() != nil {
		test.Fatal("stale desktop for different host")
	}

	click(857, 39)

	if !launcher.profileMenuOpen || launcher.tab != advancedTab || !router.Source().Focused(launcher.clickable("renameProfile")) {
		test.Fatal("profile menu did not open on the current tab")
	}

	click(285, 98)

	if launcher.profileMenuOpen || launcher.tab != advancedTab {
		test.Fatal("clicking outside the profile menu changed the tab")
	}

	click(857, 39)
	router.MoveFocus(key.FocusForward)
	draw()

	if !launcher.profileMenuOpen || !router.Source().Focused(launcher.clickable("duplicate")) {
		test.Fatal("Tab did not move focus within the menu")
	}

	router.MoveFocus(key.FocusForward)
	draw()
	router.MoveFocus(key.FocusForward)
	draw()

	if launcher.profileMenuOpen {
		test.Fatal("the menu stayed open after Tab moved focus outside")
	}

	click(857, 39)
	click(815, 137)

	if !launcher.profileMenuOpen || !launcher.confirm || len(launcher.cfg.Profiles) != 1 {
		test.Fatal("profile deletion did not wait for confirmation")
	}

	router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	draw()

	if launcher.profileMenuOpen || launcher.confirm || launcher.tab != advancedTab || !router.Source().Focused(launcher.clickable("more")) {
		test.Fatal("Escape did not dismiss the menu and restore trigger focus")
	}

	click(857, 39)
	click(815, 137)
	click(815, 137)

	if launcher.profileMenuOpen || launcher.confirm || len(launcher.cfg.Profiles) != 0 {
		test.Fatal("confirmed deletion did not remove the profile and close the menu")
	}

	click(90, 616)

	if !launcher.settingsOpen {
		test.Fatal("settings did not open")
	}

	click(750, 270)

	if !launcher.settingsOpen {
		test.Fatal("settings Back button extended across the form")
	}

	click(276, 270)

	if launcher.settingsOpen {
		test.Fatal("settings Back button did not close settings")
	}
}

func TestLauncherWordDeletion(test *testing.T) {
	launcher := newLauncher(test.TempDir())

	var (
		ops    op.Ops
		router input.Router
	)

	draw := func(focus *widget.Editor) {
		ops.Reset()
		ctx := gl.Context{
			Constraints: gl.Exact(image.Pt(900, 650)),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Now:         time.Now(),
			Ops:         &ops,
			Source:      router.Source(),
		}

		if focus != nil {
			ctx.Execute(key.FocusCmd{Tag: focus})
		}

		launcher.layout(ctx)
		router.Frame(&ops)
	}

	press := func(name key.Name, modifiers key.Modifiers) {
		router.Queue(key.Event{Name: name, Modifiers: modifiers, State: key.Press})
		draw(nil)
	}

	check := func(editor *widget.Editor, want string) {
		test.Helper()
		if got := editor.Text(); got != want {
			test.Fatalf("text = %q, want %q", got, want)
		}
	}

	launcher.name.SetText("main cafe\u0301  ")
	draw(&launcher.name)
	launcher.name.SetCaret(launcher.name.Len(), launcher.name.Len())
	press(key.NameDeleteBackward, key.ModCtrl)
	check(&launcher.name, "main ")
	press("Z", key.ModCtrl)
	check(&launcher.name, "main cafe\u0301  ")
	launcher.name.SetCaret(4, 0)
	press(key.NameDeleteForward, key.ModCtrl)
	check(&launcher.name, " cafe\u0301  ")

	launcher.search.SetText("  remote desktop")
	draw(&launcher.search)
	press(key.NameDeleteForward, key.ModCtrl)
	check(&launcher.search, " desktop")
	press(key.NameDeleteForward, 0)
	check(&launcher.search, "desktop")
}
