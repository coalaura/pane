package main

import (
	"fmt"
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func (launcher *launcher) changeTab(tab int) {
	launcher.tab = tab
	launcher.menu = ""
	launcher.confirm = false
	launcher.showHosts = false
	launcher.cursorOpen = false
	launcher.form.Position = gl.Position{}
}

func (launcher *launcher) rename() {
	launcher.changeTab(connectionTab)
	launcher.focusEditor = &launcher.name
}

func (launcher *launcher) newProfile(duplicate bool) {
	draft := defaults()

	if duplicate {
		var err error

		draft, err = launcher.profile()
		if err != nil {
			launcher.report(err)

			return
		}

		base := draft.Name + " copy"
		draft.Name = base

		for suffix := 2; launcher.cfg.index(draft.Name) >= 0; suffix++ {
			draft.Name = fmt.Sprintf("%s %d", base, suffix)
		}
	}

	launcher.search.SetText("")
	launcher.edit(draft)
	launcher.original = ""
	launcher.rename()
}

func (launcher *launcher) menuRows(add func(unit.Dp, element)) {
	if launcher.menu == "settings" {
		add(22, launcher.label("Settings", 17, ink, true))
		grid := !launcher.cfg.HideGrid

		add(14, func(ctx contextUI) dims {
			dimensions := launcher.toggle("grid", "Show grid in crop preview", &grid)(ctx)

			if grid == launcher.cfg.HideGrid {
				cfg := launcher.cfg
				cfg.HideGrid = !grid

				err := cfg.save(launcher.path)
				if err != nil {
					launcher.report(err)
				} else {
					launcher.cfg = cfg
				}

				launcher.menu = "settings"
			}

			return dimensions
		})

		add(12, launcher.paragraph(launcher.path, 12, muted))
	} else {
		add(20, launcher.button("renameProfile", "Rename", editIcon, outlined, launcher.rename))

		add(10, launcher.button("duplicate", "Duplicate", duplicateIcon, outlined, func() {
			launcher.newProfile(true)
		}))

		if launcher.original != "" {
			label := "Delete profile"

			if launcher.confirm {
				label = "Confirm deletion of " + launcher.original
			}

			add(10, launcher.button("delete", label, deleteIcon, warning, func() {
				launcher.remove()

				if launcher.confirm {
					launcher.menu = "profile"
				}
			}))
		}
	}

	add(16, launcher.button("back", "Back", nil, plain, func() {
		launcher.changeTab(launcher.tab)
	}))
}

func (launcher *launcher) pasteCrop(ctx contextUI) {
	ctx.Execute(clipboard.ReadCmd{Tag: &launcher.crop})
}

func (launcher *launcher) readCrop(input transfer.DataEvent) {
	reader := input.Open()
	defer reader.Close()

	data, err := io.ReadAll(io.LimitReader(reader, 129))
	if err != nil {
		launcher.report(err)

		return
	}

	text := strings.TrimSpace(string(data))
	if text == "" || len(data) > 128 {
		launcher.notice("Paste a crop like 1920x1080+0+0")

		return
	}

	bounds := launcher.desktop().bounds()
	if bounds.Empty() {
		bounds = image.Rect(0, 0, 65535, 65535)
	}

	crop, err := parseCrop(text, bounds)
	if err != nil {
		launcher.report(err)

		return
	}

	launcher.setCrop(crop)
}

func (launcher *launcher) shortcuts(ctx contextUI) {
	event.Op(ctx.Ops, &launcher.crop)

	filters := []event.Filter{
		transfer.TargetFilter{Target: &launcher.crop, Type: "application/text"},
		key.Filter{Name: key.NameEscape},
	}

	names := []key.Name{"1", "2", "3", "K", "N", "S"}

	for _, name := range names {
		filters = append(filters, key.Filter{Name: name, Required: key.ModCtrl})
	}

	// Leave Enter and ordinary paste to the focused control.
	editing := ctx.Focused(&launcher.search)

	for ed := range launcher.fields {
		if ctx.Focused(ed) {
			editing = true

			break
		}
	}

	if !editing {
		filters = append(filters, key.Filter{Name: "/"})

		if launcher.tab == displayTab && launcher.menu == "" {
			filters = append(filters, key.Filter{Name: "V", Required: key.ModCtrl})
		}

		if launcher.menu == "" && !launcher.cursorOpen && !launcher.showHosts && !launcher.buttonFocused(ctx) {
			filters = append(filters, key.Filter{Name: key.NameReturn})
		}
	}

	for {
		inputEvent, ok := ctx.Event(filters...)
		if !ok {
			return
		}

		switch input := inputEvent.(type) {
		case transfer.DataEvent:
			launcher.readCrop(input)
		case key.Event:
			if input.State != key.Press {
				continue
			}

			switch input.Name {
			case "1", "2", "3":
				launcher.changeTab(int(input.Name[0] - '1'))
			case "N":
				launcher.newProfile(false)
			case "S":
				launcher.submit(false)
			case "/", "K":
				launcher.focusEditor = &launcher.search
			case "V":
				launcher.pasteCrop(ctx)
			case key.NameReturn:
				launcher.submit(true)
			case key.NameEscape:
				launcher.changeTab(launcher.tab)
				ctx.Execute(key.FocusCmd{})
			}
		}

		ctx.Execute(op.InvalidateCmd{})
	}
}

func (launcher *launcher) buttonFocused(ctx contextUI) bool {
	for _, button := range launcher.buttons {
		if ctx.Focused(button) {
			return true
		}
	}

	return false
}
