package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/system"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type prompt struct {
	label  string
	answer chan []byte
}

type sessionEvent struct {
	ask       *prompt
	connected bool
	done      bool
	err       error
	desktop   *desktopLayout
}

type launcher struct {
	fields                           map[*widget.Editor]*widget.Clickable
	window                           *app.Window
	theme                            *material.Theme
	path                             string
	cfg                              settings
	loadErr                          error
	hosts                            []string
	original                         string
	name, address, host, config      widget.Editor
	password                         widget.Editor
	crop                             [4]widget.Editor
	ssh, hybrid, full, invert, debug bool
	confirm, showHosts, cursorOpen   bool
	settingsOpen, profileMenuOpen    bool
	search, port                     widget.Editor
	tab                              int
	preview                          cropMap
	target                           profile
	initial                          profile
	focusEditor                      *widget.Editor
	probing                          bool
	finished                         chan error
	mode, cursor, backend            int
	buttons                          map[string]*widget.Clickable
	form, side, hostList             widget.List
	status                           string
	failure                          bool
	events                           chan sessionEvent
	busy, connected                  bool
	ask                              *prompt
	focus                            bool
}

var cursorNames = []string{"software", "local", "server"}

func (launcher *launcher) restore() {
	draft := defaults()

	index := launcher.cfg.index(launcher.cfg.Last)
	if index >= 0 {
		draft = launcher.cfg.Profiles[index]
	} else if len(launcher.cfg.Profiles) > 0 {
		draft = launcher.cfg.Profiles[0]
	}

	launcher.edit(draft)
}

func (launcher *launcher) edit(entry profile) {
	launcher.original = entry.Name
	launcher.name.SetText(entry.Name)

	host, port, err := net.SplitHostPort(entry.Address)
	if err != nil {
		host = entry.Address
		port = "5900"
	}

	launcher.address.SetText(host)
	launcher.port.SetText(port)
	launcher.target = entry
	launcher.initial = entry
	launcher.preview = cropMap{}
	launcher.cursorOpen = false
	launcher.host.SetText(entry.SSH)
	launcher.config.SetText(entry.Config)
	launcher.ssh = entry.SSH != ""
	launcher.backend = 0

	if entry.Backend == "system" {
		launcher.backend = 1
	}

	launcher.hybrid = entry.Hybrid
	launcher.full = entry.Full
	launcher.invert = entry.Invert
	launcher.debug = entry.Debug
	launcher.cursor = slices.Index(cursorNames, entry.Cursor)
	launcher.mode = 0

	for index := range launcher.crop {
		launcher.crop[index].SetText("")
	}

	if entry.Select {
		launcher.mode = 1
	} else if entry.Crop != "" {
		launcher.mode = 2

		matches := geometry.FindStringSubmatch(entry.Crop)
		if matches != nil {
			for index := range launcher.crop {
				launcher.crop[index].SetText(matches[index+1])
			}
		}
	}

	launcher.status = ""
	launcher.confirm = false
	launcher.showHosts = false
	launcher.settingsOpen = false
	launcher.profileMenuOpen = false
	launcher.form.Position = gl.Position{}
	launcher.hostList.Position = gl.Position{}
}

func (launcher *launcher) profile() (profile, error) {
	return launcher.collect(false)
}

func (launcher *launcher) collect(probe bool) (profile, error) {
	draft := defaults()
	draft.Name = strings.TrimSpace(launcher.name.Text())
	host := strings.TrimSpace(launcher.address.Text())
	draft.Address = net.JoinHostPort(strings.Trim(host, "[]"), strings.TrimSpace(launcher.port.Text()))

	if launcher.ssh {
		draft.SSH = strings.TrimSpace(launcher.host.Text())
		if draft.SSH == "" {
			return draft, errors.New("choose an SSH host or enter user@host")
		}

		if launcher.backend == 1 {
			draft.Backend = "system"
			draft.Config = strings.TrimSpace(launcher.config.Text())
		} else {
			draft.Hybrid = launcher.hybrid
		}
	}

	if draft.Name == "" {
		draft.Name = draft.SSH
		if draft.Name == "" {
			draft.Name = draft.Address
		}
	}

	draft.Cursor = cursorNames[launcher.cursor]
	draft.Full = launcher.full
	draft.Invert = launcher.invert
	draft.Debug = launcher.debug
	draft.Select = launcher.mode == 1

	if launcher.mode == 2 && !probe {
		draft.Crop = fmt.Sprintf("%sx%s+%s+%s", launcher.crop[0].Text(), launcher.crop[1].Text(), launcher.crop[2].Text(), launcher.crop[3].Text())
	}

	if sameTarget(launcher.target, draft) {
		draft.Desktop = launcher.target.Desktop
	}

	return draft, draft.validate()
}

func (launcher *launcher) report(err error) {
	launcher.status = err.Error()
	launcher.failure = true
	log.Print(err)
}

func (launcher *launcher) notice(message string) {
	launcher.failure = false
	launcher.status = message
}

func (launcher *launcher) copyCommand(gtx gl.Context) {
	draft, err := launcher.profile()
	if err != nil {
		launcher.report(err)

		return
	}

	gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(draft.command()))})

	launcher.notice("Command copied")
}

func (launcher *launcher) remove() {
	if !launcher.confirm {
		launcher.confirm = true

		return
	}

	index := launcher.cfg.index(launcher.original)
	if index < 0 {
		return
	}

	cfg := launcher.cfg
	cfg.Profiles = slices.Delete(slices.Clone(cfg.Profiles), index, index+1)

	if cfg.Last == launcher.original {
		cfg.Last = ""
		if len(cfg.Profiles) > 0 {
			cfg.Last = cfg.Profiles[0].Name
		}
	}

	err := cfg.save(launcher.path)
	if err != nil {
		launcher.report(err)

		return
	}

	launcher.cfg = cfg
	launcher.restore()
}

func (launcher *launcher) submit(connect bool) {
	if launcher.busy {
		return
	}

	draft, err := launcher.profile()
	if err != nil {
		launcher.report(err)

		return
	}

	if launcher.loadErr != nil {
		launcher.report(errors.New("fix pane.yml before saving"))

		return
	}

	cfg, err := launcher.cfg.with(launcher.original, draft)
	if err != nil {
		launcher.report(err)

		return
	}

	if !connect {
		err := cfg.save(launcher.path)
		if err != nil {
			launcher.report(err)

			return
		}

		launcher.cfg = cfg
		launcher.initial = draft
		launcher.target = draft
		launcher.original = draft.Name
		launcher.name.SetText(draft.Name)
		launcher.confirm = false
		launcher.notice("Profile saved")

		return
	}

	launcher.busy = true
	launcher.notice("")

	go launcher.session(cfg, draft, false)
}

func (launcher *launcher) detect() {
	if launcher.busy {
		return
	}

	draft, err := launcher.collect(true)
	if err != nil {
		launcher.report(err)

		return
	}

	launcher.busy = true
	launcher.probing = true
	go launcher.session(settings{}, draft, true)
}

// A probe never opens the viewer or writes a profile. After a successful
// launch the viewer thread outlives Gio and owns all subsequent profile writes.
func (launcher *launcher) session(cfg settings, entry profile, probe bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	send := func(event sessionEvent) {
		launcher.events <- event
		launcher.window.Invalidate()
	}

	ui := sessionUI{secret: func(label string) ([]byte, error) {
		request := &prompt{label: strings.TrimSuffix(strings.TrimSpace(label), ":"), answer: make(chan []byte, 1)}
		send(sessionEvent{ask: request})

		pass := <-request.answer
		if pass == nil {
			return nil, errors.New("authentication cancelled")
		}

		return pass, nil
	}}

	var (
		detected *desktopLayout
		saveErr  error
		started  bool
	)

	if probe {
		ui.probe = func(desktop *desktopLayout) {
			detected = desktop
		}
	} else {
		current := &cfg.Profiles[cfg.index(entry.Name)]

		save := func() {
			saveErr = cfg.save(launcher.path)
		}

		ui.connected = func(size image.Point) {
			if current.Desktop.bounds().Size() != size {
				current.Desktop = desktopFor(size)
			}

			save()
			started = true
			send(sessionEvent{connected: true})
		}

		ui.layoutChanged = func(desktop *desktopLayout) {
			prev := current.Desktop
			if prev != nil && prev.bounds() == desktop.bounds() && slices.Equal(prev.Monitors, desktop.Monitors) {
				return
			}

			current.Desktop = desktop
			save()
		}

		ui.cropChanged = func(crop string) {
			current.Select = false
			current.Crop = crop
			save()
		}
	}

	err := newCommand(ui.run).Run(context.Background(), append([]string{"pane"}, entry.args()...))
	if errors.Is(err, errQuit) {
		err = nil
	}

	if saveErr != nil {
		err = errors.Join(err, fmt.Errorf("save settings: %w", saveErr))
	}

	if started {
		launcher.finished <- err

		return
	}

	send(sessionEvent{done: true, err: err, desktop: detected})
}

func (launcher *launcher) receive() {
	for {
		select {
		case event := <-launcher.events:
			switch {
			case event.ask != nil:
				launcher.ask = event.ask
				launcher.focus = true
			case event.connected:
				launcher.connected = true
			case event.done:
				launcher.busy = false
				launcher.probing = false

				if event.err != nil {
					launcher.report(event.err)

					continue
				}

				desktop := event.desktop
				if desktop != nil {
					launcher.target, _ = launcher.collect(true)
					launcher.target.Desktop = desktop

					if len(desktop.Monitors) == 0 {
						launcher.notice("Server reported desktop bounds only.")
					} else {
						launcher.notice(fmt.Sprintf("%d displays detected", len(desktop.Monitors)))
					}
				}
			}
		default:
			return
		}
	}
}

func (launcher *launcher) answer(ok bool) {
	if launcher.ask == nil {
		return
	}

	var secret []byte

	if ok {
		secret = []byte(launcher.password.Text())
	}

	launcher.password = widget.Editor{SingleLine: true, Submit: true, Mask: '•'}
	launcher.ask.answer <- secret
	launcher.ask = nil
}

func (launcher *launcher) loop() error {
	window := launcher.window
	window.Option(app.Title("pane"), app.Size(unit.Dp(900), unit.Dp(650)), app.MinSize(unit.Dp(710), unit.Dp(480)))

	var ops op.Ops

	for next := firstWindowEvent(window.Event); ; next = window.Event() {
		switch event := next.(type) {
		case app.ViewEvent:
			styleWindow(event)
		case app.DestroyEvent:
			if launcher.connected {
				return errors.Join(event.Err, <-launcher.finished)
			}

			return event.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)

			closeNow := false

			if !launcher.connected {
				launcher.receive()
				closeNow = launcher.connected
			}

			if launcher.ask != nil {
				if launcher.focus {
					gtx.Execute(key.FocusCmd{Tag: &launcher.password})
					launcher.focus = false
				}

				handleWordDeletion(gtx, &launcher.password)

				for {
					ev, ok := launcher.password.Update(gtx)
					if !ok {
						break
					}

					if _, ok := ev.(widget.SubmitEvent); ok {
						launcher.answer(true)

						break
					}
				}
			}

			launcher.layout(gtx)

			event.Frame(gtx.Ops)

			if closeNow {
				window.Perform(system.ActionClose)
			}
		}
	}
}

func sameTarget(first, second profile) bool {
	return first.Address == second.Address && first.SSH == second.SSH && first.Backend == second.Backend && first.Config == second.Config
}

func launch() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}

	err = startGUILog(home)
	if err != nil {
		log.Printf("open pane log: %v", err)
	}

	go func() {
		err := newLauncher(home).loop()
		if err != nil {
			log.Print(err)
			os.Exit(1)
		}

		os.Exit(0)
	}()

	app.Main()
}

func startGUILog(home string) error {
	dir := filepath.Join(home, ".local")

	err := os.MkdirAll(dir, 0700)
	if err != nil {
		return err
	}

	file, err := os.OpenFile(filepath.Join(dir, "pane.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}

	os.Stdout = file
	os.Stderr = file

	log.SetOutput(file)
	log.Printf("pane %s", version)

	return nil
}

func newLauncher(home string) *launcher {
	ui := &launcher{
		fields:   make(map[*widget.Editor]*widget.Clickable),
		window:   new(app.Window),
		theme:    material.NewTheme(),
		path:     settingsPath(home),
		hosts:    aliases(home),
		buttons:  make(map[string]*widget.Clickable),
		events:   make(chan sessionEvent, 8),
		finished: make(chan error, 1),
	}

	ui.theme.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	ui.theme.Palette = material.Palette{Fg: ink, Bg: base, ContrastBg: accent, ContrastFg: base}
	ui.form.Axis = gl.Vertical
	ui.side.Axis = gl.Vertical
	ui.hostList.Axis = gl.Vertical

	ui.port.Filter = "0123456789"
	ui.port.MaxLen = 5
	editors := []*widget.Editor{&ui.port, &ui.search, &ui.name, &ui.address, &ui.host, &ui.config, &ui.password}

	for _, ed := range editors {
		ed.SingleLine = true
	}

	for index := range ui.crop {
		ed := &ui.crop[index]
		ed.SingleLine = true
		ed.Filter = "0123456789"
		ed.MaxLen = 5
	}

	ui.password.Mask = '•'
	ui.password.Submit = true
	ui.cfg, ui.loadErr = loadSettings(ui.path)
	ui.restore()

	return ui
}
