package main

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

const (
	plain style = iota
	outlined
	primary
	active
	warning
)

type contextUI = gl.Context

type dims = gl.Dimensions

type element = gl.Widget

type style int

var (
	base     = rgb(0x171b21)
	rail     = rgb(0x101419)
	field    = rgb(0x101319)
	line     = rgb(0x303740)
	edge     = rgb(0x39424e)
	hover    = rgb(0x28313a)
	selected = rgb(0x203b39)
	mint     = rgb(0x6be1c2)
	ink      = rgb(0xeaf0f5)
	muted    = rgb(0xa4b0bf)
	faint    = rgb(0x83909f)
	danger   = rgb(0xff958b)
)

var (
	monitorIcon = icon(icons.HardwareDesktopWindows)
	addIcon     = icon(icons.ContentAdd)
	arrowIcon   = icon(icons.NavigationArrowForward)
	copyIcon    = icon(icons.ContentContentCopy)
	deleteIcon  = icon(icons.ActionDelete)
	saveIcon    = icon(icons.ContentSave)
	upIcon      = icon(icons.NavigationExpandLess)
	downIcon    = icon(icons.NavigationExpandMore)
	tuneIcon    = icon(icons.ImageTune)
	checkIcon   = icon(icons.NavigationCheck)
	lockIcon    = icon(icons.ActionLock)
)

func (u *launcher) label(title string, size unit.Sp, c color.NRGBA, bold bool) element {
	return func(g contextUI) dims {
		g.Constraints.Min.Y = 0

		l := material.Label(u.theme, size, title)
		l.Color = c
		l.MaxLines = 1

		if bold {
			l.Font.Weight = font.Bold
		}

		return l.Layout(g)
	}
}

func (u *launcher) clickable(id string) *widget.Clickable {
	b := u.buttons[id]
	if b == nil {
		b = new(widget.Clickable)
		u.buttons[id] = b
	}

	return b
}

func (u *launcher) click(g contextUI, id string, action func(), draw func(contextUI, bool) dims) dims {
	b := u.clickable(id)
	if b.Clicked(g) {
		if id != "delete" {
			u.confirm = false
		}

		if id != "hosts" {
			u.showHosts = false
		}

		u.status = ""
		action()
		g.Execute(op.InvalidateCmd{})
	}

	return b.Layout(g, func(g contextUI) dims {
		pointer.CursorPointer.Add(g.Ops)

		return draw(g, b.Hovered() || b.Pressed() || g.Focused(b))
	})
}

func (u *launcher) button(id, title string, ic *widget.Icon, kind style, action func()) element {
	return func(g contextUI) dims {
		return u.click(fixed(g, 36), id, action, func(g contextUI, hot bool) dims {
			fg := ink
			bg := base
			stroke := color.NRGBA{}

			switch kind {
			case primary:
				fg = rail
				bg = mint
			case outlined:
				stroke = edge
			case active:
				fg = mint
				bg = selected
				stroke = rgb(0x42796e)
			case warning:
				fg = danger
			case plain:
				fg = muted
			}

			if hot {
				if kind == primary {
					bg = rgb(0x91eed6)
				} else {
					bg = hover
					stroke = faint
				}
			}

			panel(g, bg, stroke)

			return gl.Center.Layout(g, func(g contextUI) dims {
				if ic == nil {
					return u.label(title, 13, fg, kind == primary)(g)
				}

				if title == "" {
					return glyph(ic, 18, fg)(g)
				}

				return row(g, gl.Rigid(glyph(ic, 17, fg)), gl.Rigid(gap(7)), gl.Rigid(u.label(title, 13, fg, kind == primary)))
			})
		})
	}
}

func (u *launcher) input(ed *widget.Editor, hint string) element {
	return func(g contextUI) dims {
		g = fixed(g, 38)

		stroke := edge

		if g.Focused(ed) {
			stroke = mint
		}

		panel(g, field, stroke)

		// The editor's hit area excludes the padding.
		b := u.fields[ed]
		if b == nil {
			b = new(widget.Clickable)
			u.fields[ed] = b
		}

		if b.Clicked(g) {
			g.Execute(key.FocusCmd{Tag: ed})
		}

		b.Layout(g, func(g contextUI) dims {
			pointer.CursorText.Add(g.Ops)

			return dims{Size: g.Constraints.Max}
		})

		return padded(11, 0, func(g contextUI) dims {
			return gl.W.Layout(g, func(g contextUI) dims {
				g.Constraints.Min.Y = 0
				g.Constraints.Min.X = g.Constraints.Max.X

				editor := material.Editor(u.theme, ed, hint)
				editor.TextSize = 14
				editor.HintColor = faint
				editor.SelectionColor = rgb(0x305a56)

				return editor.Layout(g)
			})
		})(g)
	}
}

func (u *launcher) labeled(title string, body element) element {
	return func(g contextUI) dims {
		return col(g, gl.Rigid(u.label(title, 13, muted, false)), gl.Rigid(gap(7)), gl.Rigid(body))
	}
}

func (u *launcher) segments(id string, names []string, value *int) element {
	return func(g contextUI) dims {
		parts := make([]gl.FlexChild, 0, max(0, 2*len(names)-1))

		for i, name := range names {
			if i > 0 {
				parts = append(parts, gl.Rigid(gap(5)))
			}

			kind := outlined

			if *value == i {
				kind = active
			}

			parts = append(parts, gl.Flexed(1, u.button(id+strconv.Itoa(i), name, nil, kind, func() {
				*value = i
			})))
		}

		return row(g, parts...)
	}
}

func (u *launcher) toggle(id, title string, value *bool) element {
	return func(g contextUI) dims {
		return u.click(fixed(g, 34), id, func() {
			*value = !*value
		}, func(g contextUI, hot bool) dims {
			c := edge

			if hot {
				c = muted
			}

			return row(g, gl.Rigid(func(g contextUI) dims {
				n := g.Dp(17)
				g.Constraints = gl.Exact(image.Pt(n, n))

				if *value {
					panel(g, mint, color.NRGBA{})

					return gl.Center.Layout(g, glyph(checkIcon, 15, rail))
				}

				panel(g, field, c)

				return dims{Size: g.Constraints.Max}
			}), gl.Rigid(gap(9)), gl.Flexed(1, u.label(title, 13, ink, false)))
		})
	}
}

func (u *launcher) list(g contextUI, state *widget.List, n int, fn gl.ListElement) dims {
	l := material.List(u.theme, state)
	l.AnchorStrategy = material.Overlay
	l.Indicator.CornerRadius = 1
	l.Indicator.MinorWidth = 4
	l.Indicator.Color = edge
	l.Indicator.HoverColor = muted

	return l.Layout(g, n, fn)
}

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 255}
}

func icon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}

	return ic
}

func glyph(ic *widget.Icon, sz unit.Dp, c color.NRGBA) element {
	return func(g contextUI) dims {
		n := g.Dp(sz)
		g.Constraints = gl.Exact(image.Pt(n, n))

		return ic.Layout(g, c)
	}
}

func gap(n unit.Dp) element {
	return gl.Spacer{Width: n, Height: n}.Layout
}

func row(g contextUI, children ...gl.FlexChild) dims {
	return (gl.Flex{Alignment: gl.Middle}).Layout(g, children...)
}

func col(g contextUI, children ...gl.FlexChild) dims {
	return (gl.Flex{Axis: gl.Vertical}).Layout(g, children...)
}

func fill(g contextUI, c color.NRGBA) {
	paint.FillShape(g.Ops, c, clip.Rect{Max: g.Constraints.Max}.Op())
}

func panel(g contextUI, bg, border color.NRGBA) {
	rect := image.Rectangle{Max: g.Constraints.Max}

	if border.A != 0 {
		paint.FillShape(g.Ops, border, clip.UniformRRect(rect, 2).Op(g.Ops))
		rect = rect.Inset(1)
	}

	paint.FillShape(g.Ops, bg, clip.UniformRRect(rect, 1).Op(g.Ops))
}

func fixed(g contextUI, h unit.Dp) contextUI {
	g.Constraints.Max.Y = g.Dp(h)
	g.Constraints.Min = g.Constraints.Max

	return g
}

func width(n unit.Dp, w element) element {
	return func(g contextUI) dims {
		g.Constraints.Max.X = min(g.Dp(n), g.Constraints.Max.X)
		g.Constraints.Min.X = g.Constraints.Max.X

		return w(g)
	}
}

func padded(x, y unit.Dp, w element) element {
	return func(g contextUI) dims {
		return (gl.Inset{Left: x, Right: x, Top: y, Bottom: y}).Layout(g, w)
	}
}

func divider(g contextUI) dims {
	g.Constraints.Max.Y = 1
	fill(g, line)

	return dims{Size: g.Constraints.Max}
}
