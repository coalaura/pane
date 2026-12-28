package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
	saved     *settings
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
	advanced, confirm, showHosts     bool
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

func (u *launcher) restore() {
	p := defaults()

	i := u.cfg.index(u.cfg.Last)
	if i >= 0 {
		p = u.cfg.Profiles[i]
	} else if len(u.cfg.Profiles) > 0 {
		p = u.cfg.Profiles[0]
	}

	u.edit(p)
}

func (u *launcher) edit(p profile) {
	u.original = p.Name
	u.name.SetText(p.Name)
	u.address.SetText(p.Address)
	u.host.SetText(p.SSH)
	u.config.SetText(p.Config)
	u.ssh = p.SSH != ""
	u.backend = 0

	if p.Backend == "system" {
		u.backend = 1
	}

	u.hybrid = p.Hybrid
	u.full = p.Full
	u.invert = p.Invert
	u.debug = p.Debug
	u.cursor = slices.Index(cursorNames, p.Cursor)
	u.mode = 0

	for i := range u.crop {
		u.crop[i].SetText("")
	}

	if p.Select {
		u.mode = 1
	} else if p.Crop != "" {
		u.mode = 2

		m := geometry.FindStringSubmatch(p.Crop)
		if m != nil {
			for i := range u.crop {
				u.crop[i].SetText(m[i+1])
			}
		}
	}

	u.status = ""
	u.confirm = false
	u.showHosts = false
	u.advanced = false
	u.form.Position = gl.Position{}
	u.hostList.Position = gl.Position{}
}

func (u *launcher) profile() (profile, error) {
	p := defaults()
	p.Name = strings.TrimSpace(u.name.Text())
	p.Address = strings.TrimSpace(u.address.Text())

	if u.ssh {
		p.SSH = strings.TrimSpace(u.host.Text())
		if p.SSH == "" {
			return p, errors.New("choose an SSH host or enter user@host")
		}

		if u.backend == 1 {
			p.Backend = "system"
			p.Config = strings.TrimSpace(u.config.Text())
		} else {
			p.Hybrid = u.hybrid
		}
	}

	if p.Name == "" {
		p.Name = p.SSH
		if p.Name == "" {
			p.Name = p.Address
		}
	}

	p.Cursor = cursorNames[u.cursor]
	p.Full = u.full
	p.Invert = u.invert
	p.Debug = u.debug
	p.Select = u.mode == 1

	if u.mode == 2 {
		p.Crop = fmt.Sprintf("%sx%s+%s+%s", u.crop[0].Text(), u.crop[1].Text(), u.crop[2].Text(), u.crop[3].Text())
	}

	return p, p.validate()
}

func (u *launcher) report(err error) {
	u.status = err.Error()
	u.failure = true
}

func (u *launcher) notice(s string) {
	u.failure = false
	u.status = s
}

func (u *launcher) copyCommand(gtx gl.Context) {
	p, err := u.profile()
	if err != nil {
		u.report(err)

		return
	}

	gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(p.command()))})

	u.notice("Command copied")
}

func (u *launcher) remove() {
	if !u.confirm {
		u.confirm = true

		return
	}

	i := u.cfg.index(u.original)
	if i < 0 {
		return
	}

	cfg := u.cfg
	cfg.Profiles = slices.Delete(slices.Clone(cfg.Profiles), i, i+1)

	if cfg.Last == u.original {
		cfg.Last = ""
		if len(cfg.Profiles) > 0 {
			cfg.Last = cfg.Profiles[0].Name
		}
	}

	err := cfg.save(u.path)
	if err != nil {
		u.report(err)

		return
	}

	u.cfg = cfg
	u.restore()
}

func (u *launcher) submit(connect bool) {
	if u.busy {
		return
	}

	p, err := u.profile()
	if err != nil {
		u.report(err)

		return
	}

	if u.loadErr != nil {
		u.report(errors.New("fix pane.yml before saving"))

		return
	}

	cfg, err := u.cfg.with(u.original, p)
	if err != nil {
		u.report(err)

		return
	}

	if !connect {
		err := cfg.save(u.path)
		if err != nil {
			u.report(err)

			return
		}

		u.cfg = cfg
		u.original = p.Name
		u.name.SetText(p.Name)
		u.confirm = false
		u.notice("Profile saved")

		return
	}

	u.busy = true
	u.notice("")

	go u.session(cfg, p)
}

// Only the Gio event loop may access widgets.
func (u *launcher) session(cfg settings, p profile) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	send := func(e sessionEvent) {
		u.events <- e
		u.window.Invalidate()
	}

	var (
		saved   *settings
		saveErr error
	)

	save := func() {
		saveErr = cfg.save(u.path)
		if saveErr == nil {
			snapshot := cfg
			snapshot.Profiles = slices.Clone(cfg.Profiles)
			saved = &snapshot
		}
	}

	ui := sessionUI{
		secret: func(label string) ([]byte, error) {
			q := &prompt{label: strings.TrimSuffix(strings.TrimSpace(label), ":"), answer: make(chan []byte, 1)}
			send(sessionEvent{ask: q})

			pass := <-q.answer
			if pass == nil {
				return nil, errors.New("authentication cancelled")
			}

			return pass, nil
		},
		connected: func() {
			save()
			send(sessionEvent{connected: true})
		},
		cropChanged: func(crop string) {
			i := cfg.index(p.Name)

			cfg.Profiles[i].Select = false
			cfg.Profiles[i].Crop = crop

			save()
		},
	}

	err := newCommand(ui.run).Run(context.Background(), append([]string{"pane"}, p.args()...))
	if errors.Is(err, errQuit) {
		err = nil
	}

	if saveErr != nil {
		err = errors.Join(err, fmt.Errorf("save settings: %w", saveErr))
	}

	send(sessionEvent{done: true, err: err, saved: saved})

}

func (u *launcher) receive() {
	for {
		select {
		case event := <-u.events:
			switch {
			case event.ask != nil:
				u.ask = event.ask
				u.focus = true
			case event.connected:
				u.connected = true
			case event.done:
				u.window.Perform(system.ActionRaise)
				u.busy = false
				u.connected = false

				if event.saved != nil {
					u.cfg = *event.saved
					u.restore()
				}

				if event.err != nil {
					u.report(event.err)
				} else {
					u.notice("Disconnected")
				}
			}
		default:
			return
		}
	}
}

func (u *launcher) answer(ok bool) {
	if u.ask == nil {
		return
	}

	var secret []byte

	if ok {
		secret = []byte(u.password.Text())
	}

	u.password = widget.Editor{SingleLine: true, Submit: true, Mask: '•'}
	u.ask.answer <- secret
	u.ask = nil
}

func (u *launcher) loop() error {
	w := u.window
	w.Option(app.Title("pane"), app.Size(unit.Dp(850), unit.Dp(710)), app.MinSize(unit.Dp(710), unit.Dp(480)))

	var ops op.Ops

	for {
		switch e := w.Event().(type) {
		case app.ViewEvent:
			styleWindow(e)
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)

			u.receive()

			if u.ask != nil {
				if u.focus {
					gtx.Execute(key.FocusCmd{Tag: &u.password})
					u.focus = false
				}

				for {
					ev, ok := u.password.Update(gtx)
					if !ok {
						break
					}

					if _, ok := ev.(widget.SubmitEvent); ok {
						u.answer(true)

						break
					}
				}
			}

			u.layout(gtx)

			e.Frame(gtx.Ops)
		}
	}
}

func launch() {
	go func() {
		home, err := os.UserHomeDir()
		if err == nil {
			err = newLauncher(home).loop()
		}

		if err != nil {
			fmt.Fprintln(os.Stderr, "pane:", err)
			os.Exit(1)
		}

		os.Exit(0)
	}()

	app.Main()
}

func newLauncher(home string) *launcher {
	u := &launcher{
		fields:  make(map[*widget.Editor]*widget.Clickable),
		window:  new(app.Window),
		theme:   material.NewTheme(),
		path:    settingsPath(home),
		hosts:   aliases(home),
		buttons: make(map[string]*widget.Clickable),
		events:  make(chan sessionEvent, 8),
	}

	u.theme.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	u.theme.Palette = material.Palette{Fg: ink, Bg: base, ContrastBg: mint, ContrastFg: base}
	u.form.Axis = gl.Vertical
	u.side.Axis = gl.Vertical
	u.hostList.Axis = gl.Vertical

	editors := []*widget.Editor{&u.name, &u.address, &u.host, &u.config, &u.password}

	for _, ed := range editors {
		ed.SingleLine = true
	}

	for i := range u.crop {
		ed := &u.crop[i]
		ed.SingleLine = true
		ed.Filter = "0123456789"
		ed.MaxLen = 5
	}

	u.password.Mask = '•'
	u.password.Submit = true
	u.cfg, u.loadErr = loadSettings(u.path)
	u.restore()

	return u
}
