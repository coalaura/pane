package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const (
	connectionTab = iota
	displayTab
	advancedTab
)

func (launcher *launcher) layout(ctx contextUI) dims {
	fill(ctx, base)

	if launcher.loadErr != nil {
		return launcher.message(ctx, "Cannot read pane.yml", launcher.loadErr.Error()+"\n\n"+launcher.path+"\nCorrect the file and reopen pane. The original file has been preserved.")
	}

	if launcher.busy {
		return launcher.progress(ctx)
	}

	launcher.shortcuts(ctx)

	if launcher.profileMenuOpen {
		_, pressed := ctx.Event(pointer.Filter{Target: &launcher.profileMenuOpen, Kinds: pointer.Press})
		if pressed {
			launcher.closeProfileMenu(ctx)
		} else if !launcher.profileMenuFocused(ctx) {
			launcher.profileMenuOpen = false
			launcher.confirm = false
		}
	}

	if launcher.focusEditor != nil {
		ctx.Execute(key.FocusCmd{Tag: launcher.focusEditor})
		launcher.focusEditor.SetCaret(0, launcher.focusEditor.Len())
		launcher.focusEditor = nil
	}

	sidebar := min(unit.Dp(220), ctx.Metric.PxToDp(ctx.Constraints.Max.X)*.26)

	dimensions := row(ctx, gl.Rigid(width(sidebar, launcher.sidebar)), gl.Flexed(1, func(ctx contextUI) dims {
		return col(ctx, gl.Rigid(padded(28, 0, launcher.header)), gl.Rigid(padded(28, 0, launcher.tabs)), gl.Rigid(divider),
			gl.Flexed(1, launcher.content), gl.Rigid(divider), gl.Rigid(padded(28, 16, launcher.footer)))
	}))

	if launcher.profileMenuOpen {
		// The deferred menu sits above this click-away area.
		bounds := clip.Rect{Max: dimensions.Size}.Push(ctx.Ops)
		event.Op(ctx.Ops, &launcher.profileMenuOpen)
		bounds.Pop()
	}

	return dimensions
}

func (launcher *launcher) sidebar(ctx contextUI) dims {
	fill(ctx, rail)

	newConnection := launcher.button("new", "New connection", addIcon, plain, func() {
		launcher.newProfile(false)
	})

	settingsButton := launcher.button("settings", "Settings", settingsIcon, plain, func() {
		launcher.changeTab(launcher.tab)
		launcher.settingsOpen = true
	})

	return col(ctx, gl.Rigid(padded(22, 0, func(ctx contextUI) dims {
		return row(fixed(ctx, 78), gl.Rigid(logo), gl.Rigid(gap(10)), gl.Rigid(launcher.label("pane", 24, ink, true)))
	})), gl.Rigid(padded(15, 0, launcher.searchBox)), gl.Rigid(padded(12, 12, newConnection)),
		gl.Rigid(padded(21, 13, func(ctx contextUI) dims {
			return row(ctx, gl.Flexed(1, launcher.label("PROFILES", 11, faint, true)), gl.Rigid(launcher.label(fmt.Sprint(len(launcher.cfg.Profiles)), 11, faint, false)))
		})),
		gl.Flexed(1, launcher.profileList), gl.Rigid(padded(12, 0, divider)),
		gl.Rigid(padded(12, 16, settingsButton)))
}

func (launcher *launcher) searchBox(ctx contextUI) dims {
	ctx = fixed(ctx, 35)
	panel(ctx, field, line)

	return padded(9, 0, func(ctx contextUI) dims {
		return row(ctx, gl.Rigid(glyph(searchIcon, 17, muted)), gl.Rigid(gap(7)), gl.Flexed(1, func(ctx contextUI) dims {
			ctx.Constraints.Min.Y = 0
			ed := material.Editor(launcher.theme, &launcher.search, "Find profile")
			ed.TextSize = 13
			ed.HintColor = faint

			handleWordDeletion(ctx, &launcher.search)

			return ed.Layout(ctx)
		}), gl.Rigid(launcher.label("/", 12, muted, false)))
	})(ctx)
}

func (launcher *launcher) profileList(ctx contextUI) dims {
	query := strings.ToLower(strings.TrimSpace(launcher.search.Text()))

	var matches []profile

	for _, entry := range launcher.cfg.Profiles {
		if strings.Contains(strings.ToLower(entry.Name+" "+entry.Address+" "+entry.SSH), query) {
			matches = append(matches, entry)
		}
	}

	if len(matches) == 0 {
		msg := "No matching profiles"

		if len(launcher.cfg.Profiles) == 0 {
			msg = "Connect or save to add a profile."
		}

		return gl.NW.Layout(ctx, padded(21, 6, launcher.paragraph(msg, 13, faint)))
	}

	return launcher.list(ctx, &launcher.side, len(matches), func(ctx contextUI, index int) dims {
		entry := matches[index]

		return padded(12, 1, func(ctx contextUI) dims {
			return launcher.click(fixed(ctx, 58), "profile:"+entry.Name, func() {
				launcher.edit(entry)
			}, func(ctx contextUI, hot bool) dims {
				fg := ink
				tint := muted

				if launcher.original == entry.Name {
					fill(ctx, rgb(0x1b263b))
					block(ctx, image.Rect(0, 0, ctx.Dp(2), ctx.Constraints.Max.Y), accent)
					fg = rgb(0xc6daff)
					tint = accent
				} else if hot {
					fill(ctx, hover)
				}

				sub := entry.Address
				ic := serverIcon

				if entry.SSH != "" {
					sub = "SSH · " + entry.SSH
					ic = monitorIcon
				} else if strings.HasPrefix(entry.Address, "127.") || strings.HasPrefix(entry.Address, "localhost:") {
					ic = laptopIcon
				}

				return padded(11, 0, func(ctx contextUI) dims {
					return row(ctx, gl.Rigid(glyph(ic, 17, tint)), gl.Rigid(gap(11)), gl.Flexed(1, func(ctx contextUI) dims {
						ctx.Constraints.Min.Y = 0

						return col(ctx, gl.Rigid(launcher.label(entry.Name, 13, fg, true)), gl.Rigid(gap(4)), gl.Rigid(launcher.label(sub, 12, muted, false)))
					}))
				})(ctx)
			})
		})(ctx)
	})
}

func (launcher *launcher) header(ctx contextUI) dims {
	title := strings.TrimSpace(launcher.name.Text())
	if title == "" {
		title = "New connection"
	}

	route := launcher.address.Text() + ":" + launcher.port.Text()

	if launcher.ssh {
		route = "ssh / " + launcher.host.Text()
	}

	return row(fixed(ctx, 78), gl.Rigid(func(ctx contextUI) dims {
		ctx.Constraints.Max.X = ctx.Constraints.Max.X / 2

		return launcher.label(title, 22, ink, true)(ctx)
	}), gl.Rigid(gap(7)), gl.Rigid(width(32, launcher.button("rename", "", editIcon, plain, launcher.rename))),
		gl.Flexed(1, func(ctx contextUI) dims {

			return gl.E.Layout(ctx, func(ctx contextUI) dims {
				ctx.Constraints.Min.Y = 0

				return launcher.label(route, 12, muted, false)(ctx)
			})
		}),
		gl.Rigid(gap(9)), gl.Rigid(width(30, launcher.profileActions)))
}

func (launcher *launcher) tabs(ctx contextUI) dims {
	names := []string{"Connection", "Display", "Advanced"}
	tabIcons := []*widget.Icon{connectionIcon, monitorIcon, tuneIcon}
	parts := make([]gl.FlexChild, 0, 2*len(names)-1)

	for index, name := range names {
		ic := tabIcons[index]

		if index > 0 {
			parts = append(parts, gl.Rigid(gap(27)))
		}

		parts = append(parts, gl.Rigid(func(ctx contextUI) dims {
			ctx.Constraints.Min.Y = ctx.Dp(41)
			ctx.Constraints.Max.Y = ctx.Constraints.Min.Y

			return launcher.click(ctx, "tab"+name, func() {
				launcher.changeTab(index)
			}, func(ctx contextUI, hot bool) dims {
				tint := muted

				if hot {
					tint = ink
				}

				if launcher.tab == index {
					tint = accent
				}

				size := row(ctx, gl.Rigid(glyph(ic, 16, tint)), gl.Rigid(gap(8)), gl.Rigid(launcher.label(name, 13, tint, true)))

				if launcher.tab == index {
					block(ctx, image.Rect(0, size.Size.Y-ctx.Dp(2), size.Size.X, size.Size.Y), accent)
				}

				return size
			})
		}))
	}

	return row(ctx, parts...)
}

func (launcher *launcher) content(ctx contextUI) dims {
	var rows []element

	add := func(top unit.Dp, body element) {
		rows = append(rows, func(ctx contextUI) dims {
			return (gl.Inset{Top: top, Left: 29, Right: 29}).Layout(ctx, body)
		})
	}

	if launcher.settingsOpen {
		launcher.settingsRows(add)
	} else {
		switch launcher.tab {
		case connectionTab:
			add(16, launcher.labeled("Profile name", launcher.input(&launcher.name, "Use host name")))
			add(18, launcher.labeled("Connection type", launcher.connectionType))

			if launcher.ssh {
				add(18, launcher.labeled("SSH host", launcher.hostField))

				if launcher.showHosts || ctx.Focused(&launcher.host) {
					add(3, launcher.suggestions)
				}
			}

			add(18, func(ctx contextUI) dims {
				return row(ctx, gl.Flexed(3, launcher.labeled("VNC address", launcher.input(&launcher.address, "Host or IP"))), gl.Rigid(gap(14)), gl.Flexed(1, launcher.labeled("Port", launcher.input(&launcher.port, "5900"))))
			})

			add(21, divider)
			add(18, launcher.summary)
		case displayTab:
			add(6, launcher.viewLabel)
			add(4, launcher.segments("mode", []string{"Full desktop", "Select on connect", "Custom crop"}, &launcher.mode))

			if launcher.mode == 2 {
				add(14, launcher.cropFields)
			} else {
				hint := "Click a display or drag a region to create a custom crop."

				if launcher.mode == 1 {
					hint = "Select a region in the viewer, then press Enter."
				}

				add(14, func(ctx contextUI) dims {
					// Reserve the same row as the four inputs so dragging never shifts the map.
					return launcher.labeled("Selection", func(ctx contextUI) dims {
						return gl.W.Layout(fixed(ctx, 36), launcher.paragraph(hint, 12, muted))
					})(ctx)
				})
			}

			add(16, launcher.cropDiagram)
			add(15, launcher.cursorRow)
		case advancedTab:
			add(20, launcher.label("SSH TUNNEL", 11, faint, true))

			if launcher.ssh {
				add(14, launcher.labeled("Backend", launcher.segments("backend", []string{"Embedded", "System OpenSSH"}, &launcher.backend)))

				if launcher.backend == 1 {
					add(14, launcher.labeled("OpenSSH configuration file", launcher.input(&launcher.config, "Use default SSH config")))
					add(6, launcher.paragraph("System OpenSSH handles its own authentication prompts.", 12, muted))
				} else {
					add(14, launcher.toggle("hybrid", "Require hybrid key exchange (ML-KEM / X25519)", &launcher.hybrid))
				}
			} else {
				add(14, launcher.button("tunnel", "Configure SSH on Connection", connectionIcon, outlined, func() {
					launcher.changeTab(connectionTab)
				}))
			}

			add(20, divider)
			add(18, launcher.label("FRAMEBUFFER", 11, faint, true))
			add(9, launcher.toggle("full", "Request full desktop updates", &launcher.full))
			add(3, launcher.paragraph("Keep the local crop and receive updates for every monitor.", 12, muted))
			add(20, divider)
			add(18, launcher.label("DIAGNOSTICS", 11, faint, true))
			add(9, launcher.toggle("debug", "Log cursor information", &launcher.debug))
		}
	}

	add(6, gap(2))

	return launcher.list(ctx, &launcher.form, len(rows), func(ctx contextUI, index int) dims {
		return rows[index](ctx)
	})
}

func (launcher *launcher) connectionType(ctx contextUI) dims {
	index := 0

	if launcher.ssh {
		index = 1
	}

	size := launcher.segments("transport", []string{"Direct", "SSH tunnel"}, &index)(ctx)
	launcher.ssh = index == 1

	return size
}

func (launcher *launcher) summary(ctx contextUI) dims {
	caption := []string{"Full desktop", "Select on connect", "Custom crop"}[launcher.mode]

	if launcher.mode == 2 {
		draft, err := launcher.profile()
		if err == nil {
			caption = draft.Crop
		}
	}

	edit := launcher.button("editDisplay", "Edit", arrowIcon, plain, func() {
		launcher.changeTab(displayTab)
	})

	return row(ctx, gl.Rigid(glyph(monitorIcon, 18, ink)), gl.Rigid(gap(10)), gl.Flexed(1, launcher.labeled("Display", launcher.label(caption, 13, ink, false))), gl.Rigid(width(73, edit)))
}

func (launcher *launcher) viewLabel(ctx contextUI) dims {
	paste := launcher.button("paste", "Paste crop", nil, plain, func() {
		launcher.pasteCrop(ctx)
	})

	detect := launcher.button("detect", "Detect displays", monitorIcon, plain, launcher.detect)

	return row(ctx, gl.Flexed(1, launcher.label("View", 13, muted, false)), gl.Rigid(width(115, paste)), gl.Rigid(width(135, detect)))
}

func (launcher *launcher) cropFields(ctx contextUI) dims {
	names := []string{"Width", "Height", "X offset", "Y offset"}
	fields := make([]gl.FlexChild, 0, 2*len(names)-1)

	for index, name := range names {
		if index > 0 {
			fields = append(fields, gl.Rigid(gap(13)))
		}

		fields = append(fields, gl.Flexed(1, launcher.labeled(name, launcher.input(&launcher.crop[index], "0"))))
	}

	return row(ctx, fields...)
}

func (launcher *launcher) cursorRow(ctx contextUI) dims {
	return row(ctx, gl.Flexed(1, launcher.labeled("Cursor", launcher.cursorPicker)),
		gl.Rigid(gap(24)), gl.Flexed(1, func(ctx contextUI) dims {
			return (gl.Inset{Top: 23}).Layout(ctx, launcher.toggle("invert", "Invert scrolling", &launcher.invert))
		}))
}

func (launcher *launcher) cursorPicker(ctx contextUI) dims {
	names := []string{"Software", "Local", "Server"}

	dimensions := launcher.button("cursor", names[launcher.cursor], downIcon, outlined, func() {
		launcher.cursorOpen = !launcher.cursorOpen
	})(ctx)

	if launcher.cursorOpen {
		// Open upwards, inside the scrollable form even at the default window size.
		defer op.Offset(image.Pt(0, -3*ctx.Dp(36)-ctx.Dp(4))).Push(ctx.Ops).Pop()

		for index, name := range names {
			kind := outlined

			if index == launcher.cursor {
				kind = active
			}

			offset := op.Offset(image.Pt(0, index*ctx.Dp(36))).Push(ctx.Ops)

			launcher.button("cursor"+name, name, nil, kind, func() {
				launcher.cursor = index
			})(ctx)

			offset.Pop()
		}
	}

	return dimensions
}

func (launcher *launcher) hostField(ctx contextUI) dims {
	host := launcher.input(&launcher.host, "Search SSH aliases or enter user@host")

	toggle := launcher.button("hosts", "", downIcon, outlined, func() {
		launcher.showHosts = !launcher.showHosts
		launcher.hostList.Position = gl.Position{}

		ctx.Execute(key.FocusCmd{})
	})

	return row(ctx, gl.Flexed(1, host), gl.Rigid(gap(6)), gl.Rigid(width(38, toggle)))
}

func (launcher *launcher) suggestions(ctx contextUI) dims {
	query := strings.ToLower(strings.TrimSpace(launcher.host.Text()))

	matches := make([]string, 0, len(launcher.hosts))

	for _, host := range launcher.hosts {
		if launcher.showHosts && !ctx.Focused(&launcher.host) || strings.Contains(strings.ToLower(host), query) {
			matches = append(matches, host)
		}
	}

	if len(matches) == 0 {
		return launcher.label("No matching aliases in ~/.ssh/config. You can enter a host directly.", 12, muted, false)(ctx)
	}

	ctx = fixed(ctx, unit.Dp(min(3, len(matches))*31))

	fill(ctx, field)

	return launcher.list(ctx, &launcher.hostList, len(matches), func(ctx contextUI, index int) dims {
		name := matches[index]

		return launcher.click(fixed(ctx, 31), "alias:"+name, func() {
			launcher.host.SetText(name)
			launcher.showHosts = false
			ctx.Execute(key.FocusCmd{})
		}, func(ctx contextUI, hot bool) dims {
			if hot {
				fill(ctx, hover)
			}

			return gl.W.Layout(ctx, padded(11, 0, launcher.label(name, 13, ink, false)))
		})
	})
}

func (launcher *launcher) paragraph(text string, size unit.Sp, tint color.NRGBA) element {
	return func(ctx contextUI) dims {
		label := material.Label(launcher.theme, size, text)
		label.Color = tint

		return label.Layout(ctx)
	}
}

func (launcher *launcher) footer(ctx contextUI) dims {
	save := "Save"

	draft, err := launcher.profile()
	if err == nil && launcher.original != "" && draft != launcher.initial {
		save = "Save •"
	}

	copyCommand := launcher.button("copy", "Copy command", copyIcon, plain, func() {
		launcher.copyCommand(ctx)
	})

	saveProfile := launcher.button("save", save, nil, outlined, func() {
		launcher.submit(false)
	})

	connect := launcher.button("connect", "Connect", arrowIcon, primary, func() {
		launcher.submit(true)
	})

	return row(ctx, gl.Rigid(width(162, copyCommand)),
		gl.Flexed(1, padded(9, 0, func(ctx contextUI) dims {
			tint := accent

			if launcher.failure {
				tint = danger
			}

			return launcher.paragraph(launcher.status, 12, tint)(ctx)
		})),
		gl.Rigid(width(83, saveProfile)),
		gl.Rigid(gap(10)),
		gl.Rigid(width(127, connect)))
}

func (launcher *launcher) message(ctx contextUI, title, body string) dims {
	return gl.Center.Layout(ctx, width(430, func(ctx contextUI) dims {
		return col(ctx, gl.Rigid(launcher.label(title, 21, ink, true)), gl.Rigid(gap(13)), gl.Rigid(launcher.paragraph(body, 14, muted)))
	}))
}

func (launcher *launcher) progress(ctx contextUI) dims {
	if launcher.ask == nil {
		if launcher.connected {
			return launcher.message(ctx, "Connected", "Opening viewer…")
		}

		if launcher.probing {
			return launcher.message(ctx, "Detecting displays…", "Reading the remote desktop layout.")
		}

		return launcher.message(ctx, "Connecting…", fmt.Sprintf("Opening %s", launcher.address.Text()))
	}

	return gl.Center.Layout(ctx, width(400, func(ctx contextUI) dims {
		children := []gl.FlexChild{
			gl.Rigid(glyph(lockIcon, 24, accent)),
			gl.Rigid(gap(14)),
			gl.Rigid(launcher.paragraph(launcher.ask.label, 19, ink)),
			gl.Rigid(gap(14)),
			gl.Rigid(launcher.input(&launcher.password, "")),
			gl.Rigid(gap(8)),
			gl.Rigid(launcher.label("This credential is not saved.", 12, muted, false)),
			gl.Rigid(gap(20)),
			gl.Rigid(launcher.passwordButtons),
		}

		return col(ctx, children...)
	}))
}

func (launcher *launcher) passwordButtons(ctx contextUI) dims {
	cancel := launcher.button("cancel", "Cancel", nil, outlined, func() {
		launcher.answer(false)
	})

	proceed := launcher.button("continue", "Continue", nil, primary, func() {
		launcher.answer(true)
	})

	return row(ctx, gl.Flexed(1, cancel), gl.Rigid(gap(10)), gl.Flexed(1, proceed))
}
