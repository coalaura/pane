package main

import (
	"fmt"
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/io/transfer"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

const profileMenuPadding unit.Dp = 4

func (launcher *launcher) changeTab(tab int) {
	launcher.tab = tab
	launcher.settingsOpen = false
	launcher.profileMenuOpen = false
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

func (launcher *launcher) settingsRows(add func(unit.Dp, element)) {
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

			launcher.settingsOpen = true
		}

		return dimensions
	})

	add(12, launcher.paragraph(launcher.path, 12, muted))
	add(16, width(76, launcher.compactButton("back", "Back", backIcon, muted, func() {
		launcher.changeTab(launcher.tab)
	})))
}

func (launcher *launcher) profileActions(ctx contextUI) dims {
	trigger := launcher.click(fixed(ctx, 32), "more", func() {
		if launcher.profileMenuOpen {
			launcher.closeProfileMenu(ctx)
		} else {
			launcher.profileMenuOpen = true
			ctx.Execute(key.FocusCmd{Tag: launcher.clickable("renameProfile")})
		}
	}, func(ctx contextUI, hot bool) dims {
		semantic.Button.Add(ctx.Ops)
		semantic.LabelOp("Profile actions").Add(ctx.Ops)

		tint := muted

		if launcher.profileMenuOpen {
			panel(ctx, selected, edge)
			tint = accent
		} else if hot {
			panel(ctx, hover, faint)
			tint = ink
		}

		return gl.Center.Layout(ctx, glyph(moreIcon, 18, tint))
	})

	if launcher.profileMenuOpen {
		rows := 2
		if launcher.original != "" {
			rows++
		}

		// Defer the dropdown so it paints and receives input above the form.
		menuWidth := ctx.Dp(156)
		menuHeight := 2*ctx.Dp(profileMenuPadding) + rows*ctx.Dp(compactButtonHeight)

		offset := op.Offset(image.Pt(trigger.Size.X-menuWidth, trigger.Size.Y+ctx.Dp(4))).Push(ctx.Ops)
		record := op.Record(ctx.Ops)

		ctx.Constraints = gl.Exact(image.Pt(menuWidth, menuHeight))
		launcher.profileMenu(ctx)

		op.Defer(ctx.Ops, record.Stop())
		offset.Pop()
	}

	return trigger
}

func (launcher *launcher) profileMenu(ctx contextUI) dims {
	panel(ctx, field, edge)

	rename := launcher.compactButton("renameProfile", "Rename", editIcon, ink, launcher.rename)
	duplicate := launcher.compactButton("duplicate", "Duplicate", duplicateIcon, ink, func() {
		launcher.newProfile(true)
	})

	return padded(profileMenuPadding, profileMenuPadding, func(ctx contextUI) dims {
		if launcher.original == "" {
			return col(ctx, gl.Rigid(rename), gl.Rigid(duplicate))
		}

		label := "Delete profile"
		if launcher.confirm {
			label = "Confirm delete"
		}

		remove := launcher.compactButton("delete", label, deleteIcon, danger, func() {
			confirming := launcher.confirm
			launcher.remove()

			if confirming {
				launcher.closeProfileMenu(ctx)
			}
		})

		return col(ctx, gl.Rigid(rename), gl.Rigid(duplicate), gl.Rigid(remove))
	})(ctx)
}

func (launcher *launcher) closeProfileMenu(ctx contextUI) {
	launcher.profileMenuOpen = false
	launcher.confirm = false

	ctx.Execute(key.FocusCmd{Tag: launcher.clickable("more")})
	ctx.Execute(op.InvalidateCmd{})
}

func (launcher *launcher) profileMenuFocused(ctx contextUI) bool {
	return ctx.Focused(launcher.clickable("renameProfile")) || ctx.Focused(launcher.clickable("duplicate")) || (launcher.original != "" && ctx.Focused(launcher.clickable("delete")))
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

		if launcher.tab == displayTab && !launcher.settingsOpen && !launcher.profileMenuOpen {
			filters = append(filters, key.Filter{Name: "V", Required: key.ModCtrl})
		}

		if !launcher.settingsOpen && !launcher.profileMenuOpen && !launcher.cursorOpen && !launcher.showHosts && !launcher.buttonFocused(ctx) {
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
				if launcher.profileMenuOpen {
					launcher.closeProfileMenu(ctx)
				} else {
					launcher.changeTab(launcher.tab)
					ctx.Execute(key.FocusCmd{})
				}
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
