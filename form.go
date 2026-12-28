package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/io/key"
	gl "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func (u *launcher) layout(g contextUI) dims {
	fill(g, base)

	if u.loadErr != nil {
		body := u.loadErr.Error() + "\n\n" + u.path + "\nCorrect the file and reopen pane. The original file has been preserved."

		return u.message(g, "Cannot read pane.yml", body)
	}

	if u.busy {
		return u.progress(g)
	}

	return row(g, gl.Rigid(width(208, u.sidebar)), gl.Flexed(1, func(g contextUI) dims {
		return col(g, gl.Flexed(1, u.content), gl.Rigid(divider), gl.Rigid(u.footer))
	}))
}

func (u *launcher) sidebar(g contextUI) dims {
	fill(g, rail)

	logo := func(g contextUI) dims {
		return row(g, gl.Rigid(func(g contextUI) dims {
			n := g.Dp(30)
			g.Constraints = gl.Exact(image.Pt(n, n))

			panel(g, mint, color.NRGBA{})

			return gl.Center.Layout(g, glyph(monitorIcon, 21, rail))
		}), gl.Rigid(gap(10)), gl.Rigid(u.label("pane", 20, ink, true)))
	}

	add := u.button("new", "New connection", addIcon, outlined, func() {
		u.edit(defaults())
	})

	children := []gl.FlexChild{
		gl.Rigid(padded(20, 25, logo)),
		gl.Rigid(padded(14, 0, add)),
		gl.Rigid(gap(29)),
		gl.Rigid(padded(20, 0, u.label("SAVED PROFILES", 11, faint, true))),
		gl.Rigid(gap(9)),
		gl.Flexed(1, u.profileList),
		gl.Rigid(u.deleteButton),
	}

	return col(g, children...)
}

func (u *launcher) profileList(g contextUI) dims {
	if len(u.cfg.Profiles) == 0 {
		return gl.NW.Layout(g, padded(20, 6, u.paragraph("Connect or save to add your first profile.", 13, faint)))
	}

	return u.list(g, &u.side, len(u.cfg.Profiles), func(g contextUI, index int) dims {
		saved := u.cfg.Profiles[index]

		return padded(10, 2, func(g contextUI) dims {
			return u.click(fixed(g, 58), "profile:"+saved.Name, func() {
				u.edit(saved)
			}, func(g contextUI, hot bool) dims {
				text := ink

				if u.original == saved.Name {
					fill(g, selected)
					text = mint
				} else if hot {
					fill(g, hover)
				}

				subtitle := saved.Address

				if saved.SSH != "" {
					subtitle = "SSH  /  " + saved.SSH
				}

				return gl.W.Layout(g, padded(11, 0, func(g contextUI) dims {
					name := u.label(saved.Name, 14, text, true)
					address := u.label(subtitle, 12, muted, false)

					return col(g, gl.Rigid(name), gl.Rigid(gap(4)), gl.Rigid(address))
				}))
			})
		})(g)
	})
}

func (u *launcher) deleteButton(g contextUI) dims {
	if u.original == "" {
		return dims{}
	}

	title := "Delete profile"

	if u.confirm {
		title = "Confirm delete"
	}

	return padded(14, 17, u.button("delete", title, deleteIcon, warning, u.remove))(g)
}

func (u *launcher) content(g contextUI) dims {
	blocks := make([]element, 0, 19)

	add := func(top unit.Dp, w element) {
		blocks = append(blocks, func(g contextUI) dims {
			return (gl.Inset{Top: top, Left: 30, Right: 30}).Layout(g, w)
		})
	}

	title := "New connection"

	if u.original != "" {
		title = "Edit connection"
	}

	add(23, func(g contextUI) dims {
		save := u.button("save", "Save", saveIcon, outlined, func() {
			u.submit(false)
		})

		return row(g, gl.Flexed(1, u.label(title, 22, ink, true)), gl.Rigid(width(94, save)))
	})

	add(17, u.labeled("Profile name", u.input(&u.name, "Optional, defaults to host")))

	add(16, func(g contextUI) dims {
		address := u.labeled("VNC address", u.input(&u.address, "host:port"))

		tunnel := width(150, func(g contextUI) dims {
			return col(g, gl.Rigid(gap(24)), gl.Rigid(u.toggle("ssh", "SSH tunnel", &u.ssh)))
		})

		return row(g, gl.Flexed(1, address), gl.Rigid(gap(17)), gl.Rigid(tunnel))
	})

	if u.ssh {
		add(14, u.labeled("SSH host", u.hostField))

		if u.showHosts || g.Focused(&u.host) {
			add(4, u.suggestions)
		}
	}

	add(19, divider)
	add(16, u.labeled("Display", u.segments("mode", []string{"Full desktop", "Select on connect", "Custom crop"}, &u.mode)))

	if u.mode == 2 {
		add(13, func(g contextUI) dims {
			labels := []string{"Width", "Height", "X", "Y"}
			cells := make([]gl.FlexChild, 0, 2*len(labels)-1)

			for i, name := range labels {
				if i > 0 {
					cells = append(cells, gl.Rigid(gap(12)))
				}

				cells = append(cells, gl.Flexed(1, u.labeled(name, u.input(&u.crop[i], "0"))))
			}

			return row(g, cells...)
		})
	}

	add(17, u.labeled("Cursor", u.segments("cursor", []string{"Software", "Local", "Server"}, &u.cursor)))
	add(10, u.toggle("invert", "Invert scrolling", &u.invert))
	add(8, divider)

	add(6, func(g contextUI) dims {
		return u.click(fixed(g, 38), "advanced", func() {
			u.advanced = !u.advanced
		}, func(g contextUI, hot bool) dims {
			ic := downIcon
			c := muted

			if hot {
				c = mint
			}

			if u.advanced {
				ic = upIcon
			}

			label := u.label("Advanced settings", 14, c, true)

			return row(g, gl.Rigid(glyph(tuneIcon, 18, c)), gl.Rigid(gap(9)), gl.Flexed(1, label), gl.Rigid(glyph(ic, 19, c)))
		})
	})

	if u.advanced {
		if u.ssh {
			add(12, u.labeled("SSH backend", u.segments("backend", []string{"Embedded", "System OpenSSH"}, &u.backend)))

			if u.backend == 1 {
				add(12, u.labeled("OpenSSH config file", u.input(&u.config, "Use the default SSH config")))
				add(6, u.paragraph("System OpenSSH handles its own authentication prompts.", 12, muted))
			} else {
				add(9, u.toggle("hybrid", "Require hybrid key exchange (ML-KEM / X25519)", &u.hybrid))
			}
		}

		add(8, u.toggle("full", "Request full desktop updates", &u.full))
		add(1, u.toggle("debug", "Log cursor diagnostics", &u.debug))
		add(12, u.label("Scaling   /   Contain (preserve aspect ratio)", 13, muted, false))
	}

	add(15, gap(4))

	return u.list(g, &u.form, len(blocks), func(g contextUI, i int) dims {
		return blocks[i](g)
	})
}

func (u *launcher) hostField(g contextUI) dims {
	host := u.input(&u.host, "Search SSH aliases or enter user@host")

	toggle := u.button("hosts", "", downIcon, outlined, func() {
		u.showHosts = !u.showHosts
		u.hostList.Position = gl.Position{}

		g.Execute(key.FocusCmd{})
	})

	return row(g, gl.Flexed(1, host), gl.Rigid(gap(6)), gl.Rigid(width(38, toggle)))
}

func (u *launcher) suggestions(g contextUI) dims {
	query := strings.ToLower(strings.TrimSpace(u.host.Text()))

	matches := make([]string, 0, len(u.hosts))

	for _, h := range u.hosts {
		if u.showHosts && !g.Focused(&u.host) || strings.Contains(strings.ToLower(h), query) {
			matches = append(matches, h)
		}
	}

	if len(matches) == 0 {
		return u.label("No matching aliases in ~/.ssh/config. You can enter a host directly.", 12, muted, false)(g)
	}

	g = fixed(g, unit.Dp(min(3, len(matches))*31))

	fill(g, field)

	return u.list(g, &u.hostList, len(matches), func(g contextUI, i int) dims {
		name := matches[i]

		return u.click(fixed(g, 31), "alias:"+name, func() {
			u.host.SetText(name)
			u.showHosts = false
			g.Execute(key.FocusCmd{})
		}, func(g contextUI, hot bool) dims {
			if hot {
				fill(g, hover)
			}

			return gl.W.Layout(g, padded(11, 0, u.label(name, 13, ink, false)))
		})
	})
}

func (u *launcher) paragraph(s string, size unit.Sp, c color.NRGBA) element {
	return func(g contextUI) dims {
		l := material.Label(u.theme, size, s)
		l.Color = c

		return l.Layout(g)
	}
}

func (u *launcher) footer(g contextUI) dims {
	return padded(30, 18, func(g contextUI) dims {
		return col(g, gl.Rigid(func(g contextUI) dims {
			if u.status == "" {
				return dims{}
			}

			c := mint

			if u.failure {
				c = danger
			}

			return (gl.Inset{Bottom: 12}).Layout(g, u.paragraph(u.status, 13, c))
		}), gl.Rigid(func(g contextUI) dims {
			copyButton := u.button("copy", "Copy command", copyIcon, outlined, func() {
				u.copyCommand(g)
			})

			connect := u.button("connect", "Connect", arrowIcon, primary, func() {
				u.submit(true)
			})

			return row(g, gl.Rigid(width(158, copyButton)), gl.Flexed(1, gap(1)), gl.Rigid(width(142, connect)))
		}))
	})(g)
}

func (u *launcher) message(g contextUI, title, body string) dims {
	return gl.Center.Layout(g, width(430, func(g contextUI) dims {
		return col(g, gl.Rigid(u.label(title, 21, ink, true)), gl.Rigid(gap(13)), gl.Rigid(u.paragraph(body, 14, muted)))
	}))
}

func (u *launcher) progress(g contextUI) dims {
	if u.ask == nil {
		if u.connected {
			return u.message(g, "Connected", "Close the viewer window to return to your profiles.")
		}

		return u.message(g, "Connecting…", fmt.Sprintf("Opening %s", u.address.Text()))
	}

	return gl.Center.Layout(g, width(400, func(g contextUI) dims {
		children := []gl.FlexChild{
			gl.Rigid(glyph(lockIcon, 24, mint)),
			gl.Rigid(gap(14)),
			gl.Rigid(u.paragraph(u.ask.label, 19, ink)),
			gl.Rigid(gap(14)),
			gl.Rigid(u.input(&u.password, "")),
			gl.Rigid(gap(8)),
			gl.Rigid(u.label("This credential is not saved.", 12, muted, false)),
			gl.Rigid(gap(20)),
			gl.Rigid(u.passwordButtons),
		}

		return col(g, children...)
	}))
}

func (u *launcher) passwordButtons(g contextUI) dims {
	cancel := u.button("cancel", "Cancel", nil, outlined, func() {
		u.answer(false)
	})

	proceed := u.button("continue", "Continue", nil, primary, func() {
		u.answer(true)
	})

	return row(g, gl.Flexed(1, cancel), gl.Rigid(gap(10)), gl.Flexed(1, proceed))
}
