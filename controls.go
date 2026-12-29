package main

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"unicode"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

const compactButtonHeight unit.Dp = 30

const (
	plain style = iota
	outlined
	primary
	active
)

type contextUI = gl.Context

type dims = gl.Dimensions

type element = gl.Widget

type style int

var (
	base     = rgb(0x14161a)
	rail     = rgb(0x0e1013)
	field    = rgb(0x1a1d23)
	line     = rgb(0x2b2e35)
	edge     = rgb(0x373c46)
	hover    = rgb(0x262a33)
	selected = rgb(0x243756)
	accent   = rgb(0x94b5ff)
	ink      = rgb(0xeef1f7)
	muted    = rgb(0xa2abbb)
	faint    = rgb(0x929daf)
	danger   = rgb(0xff958b)
)

var (
	monitorIcon    = icon(icons.HardwareDesktopWindows)
	addIcon        = icon(icons.ContentAdd)
	arrowIcon      = icon(icons.NavigationArrowForward)
	backIcon       = icon(icons.NavigationArrowBack)
	copyIcon       = icon(icons.ActionCode)
	deleteIcon     = icon(icons.ActionDelete)
	resetIcon      = icon(icons.NavigationRefresh)
	editIcon       = icon(icons.EditorModeEdit)
	moreIcon       = icon(icons.NavigationMoreHoriz)
	connectionIcon = icon(icons.ContentLink)
	searchIcon     = icon(icons.ActionSearch)
	settingsIcon   = icon(icons.ActionSettings)
	serverIcon     = icon(icons.ActionDNS)
	laptopIcon     = icon(icons.HardwareLaptop)
	duplicateIcon  = icon(icons.ContentContentCopy)
	downIcon       = icon(icons.NavigationExpandMore)
	tuneIcon       = icon(icons.ImageTune)
	checkIcon      = icon(icons.NavigationCheck)
	lockIcon       = icon(icons.ActionLock)
)

func (launcher *launcher) label(title string, size unit.Sp, tint color.NRGBA, bold bool) element {
	return func(ctx contextUI) dims {
		ctx.Constraints.Min.Y = 0

		label := material.Label(launcher.theme, size, title)
		label.Color = tint
		label.MaxLines = 1

		if bold {
			label.Font.Weight = font.Bold
		}

		return label.Layout(ctx)
	}
}

func (launcher *launcher) clickable(id string) *widget.Clickable {
	clickable := launcher.buttons[id]
	if clickable == nil {
		clickable = new(widget.Clickable)
		launcher.buttons[id] = clickable
	}

	return clickable
}

func (launcher *launcher) click(ctx contextUI, id string, action func(), draw func(contextUI, bool) dims) dims {
	clickable := launcher.clickable(id)

	click, ok := clickable.Update(ctx)
	if ok {
		launcher.settingsOpen = false

		if id != "more" && id != "delete" {
			launcher.profileMenuOpen = false
		}

		if id != "cursor" {
			launcher.cursorOpen = false
		}

		if click.NumClicks == 2 && strings.HasPrefix(id, "profile:") {
			action()
			launcher.submit(true)
		} else {
			if id != "delete" {
				launcher.confirm = false
			}

			if id != "hosts" {
				launcher.showHosts = false
			}

			launcher.status = ""
			action()
		}

		ctx.Execute(op.InvalidateCmd{})
	}

	return clickable.Layout(ctx, func(ctx contextUI) dims {
		pointer.CursorPointer.Add(ctx.Ops)

		return draw(ctx, clickable.Hovered() || clickable.Pressed() || ctx.Focused(clickable))
	})
}

func (launcher *launcher) button(id, title string, ic *widget.Icon, kind style, action func()) element {
	return func(ctx contextUI) dims {
		return launcher.click(fixed(ctx, 36), id, action, func(ctx contextUI, hot bool) dims {
			fg := ink
			bg := base
			stroke := color.NRGBA{}

			switch kind {
			case primary:
				fg = rail
				bg = accent
			case outlined:
				bg = field
				stroke = edge
			case active:
				fg = accent
				bg = selected
				stroke = rgb(0x577ab8)
			case plain:
				bg = color.NRGBA{}
				fg = muted
			}

			if hot {
				if kind == primary {
					bg = rgb(0xaec9ff)
				} else {
					bg = hover
					stroke = faint
				}
			}

			panel(ctx, bg, stroke)

			if id == "cursor" {
				return padded(12, 0, func(ctx contextUI) dims {
					return row(ctx, gl.Flexed(1, launcher.label(title, 13, fg, false)), gl.Rigid(glyph(ic, 17, fg)))
				})(ctx)
			}

			if id == "new" || id == "settings" || id == "copy" {
				return padded(10, 0, func(ctx contextUI) dims {
					return row(ctx, gl.Rigid(glyph(ic, 17, fg)), gl.Rigid(gap(10)), gl.Flexed(1, launcher.label(title, 13, fg, true)))
				})(ctx)
			}

			if kind == primary && ic != nil {
				return gl.Center.Layout(ctx, func(ctx contextUI) dims {
					return row(ctx, gl.Rigid(launcher.label(title, 13, fg, true)), gl.Rigid(gap(14)), gl.Rigid(glyph(ic, 17, fg)))
				})
			}

			return gl.Center.Layout(ctx, func(ctx contextUI) dims {
				if ic == nil {
					return launcher.label(title, 13, fg, kind == primary)(ctx)
				}

				if title == "" {
					return glyph(ic, 18, fg)(ctx)
				}

				return row(ctx, gl.Rigid(glyph(ic, 17, fg)), gl.Rigid(gap(7)), gl.Rigid(launcher.label(title, 13, fg, kind == primary)))
			})
		})
	}
}

func (launcher *launcher) compactButton(id, title string, ic *widget.Icon, tint color.NRGBA, action func()) element {
	return func(ctx contextUI) dims {
		return launcher.click(fixed(ctx, compactButtonHeight), id, action, func(ctx contextUI, hot bool) dims {
			semantic.Button.Add(ctx.Ops)
			semantic.LabelOp(title).Add(ctx.Ops)

			if hot {
				panel(ctx, hover, faint)
			}

			return padded(8, 0, func(ctx contextUI) dims {
				return row(ctx, gl.Rigid(glyph(ic, 16, tint)), gl.Rigid(gap(8)), gl.Flexed(1, launcher.label(title, 13, tint, false)))
			})(ctx)
		})
	}
}

func (launcher *launcher) input(ed *widget.Editor, hint string) element {
	return func(ctx contextUI) dims {
		ctx = fixed(ctx, 36)

		stroke := edge

		if ctx.Focused(ed) {
			stroke = accent
		}

		panel(ctx, field, stroke)

		// The editor's hit area excludes the padding.
		clickable := launcher.fields[ed]
		if clickable == nil {
			clickable = new(widget.Clickable)
			launcher.fields[ed] = clickable
		}

		if clickable.Clicked(ctx) {
			ctx.Execute(key.FocusCmd{Tag: ed})
		}

		clickable.Layout(ctx, func(ctx contextUI) dims {
			pointer.CursorText.Add(ctx.Ops)

			return dims{Size: ctx.Constraints.Max}
		})

		return padded(11, 0, func(ctx contextUI) dims {
			return gl.W.Layout(ctx, func(ctx contextUI) dims {
				ctx.Constraints.Min.Y = 0
				ctx.Constraints.Min.X = ctx.Constraints.Max.X

				editor := material.Editor(launcher.theme, ed, hint)
				editor.TextSize = 13

				if ed == &launcher.address || ed == &launcher.port || ed.Filter == "0123456789" {
					editor.Font.Typeface = "Go Mono"
				}

				editor.HintColor = faint
				editor.SelectionColor = rgb(0x304971)

				handleWordDeletion(ctx, ed)

				return editor.Layout(ctx)
			})
		})(ctx)
	}
}

func (launcher *launcher) labeled(title string, body element) element {
	return func(ctx contextUI) dims {
		return col(ctx, gl.Rigid(launcher.label(title, 13, muted, false)), gl.Rigid(gap(7)), gl.Rigid(body))
	}
}

func (launcher *launcher) segments(id string, names []string, value *int) element {
	return func(ctx contextUI) dims {
		parts := make([]gl.FlexChild, 0, max(0, 2*len(names)-1))

		for index, name := range names {
			if index > 0 {
				parts = append(parts, gl.Rigid(gap(1)))
			}

			var mark *widget.Icon

			kind := outlined

			if *value == index {
				kind = active
				mark = checkIcon
			}

			parts = append(parts, gl.Flexed(1, launcher.button(id+strconv.Itoa(index), name, mark, kind, func() {
				*value = index
			})))
		}

		return row(ctx, parts...)
	}
}

func (launcher *launcher) toggle(id, title string, value *bool) element {
	return func(ctx contextUI) dims {
		return launcher.click(fixed(ctx, 34), id, func() {
			*value = !*value
		}, func(ctx contextUI, hot bool) dims {
			tint := edge

			if hot {
				tint = muted
			}

			return row(ctx, gl.Rigid(func(ctx contextUI) dims {
				size := ctx.Dp(17)
				ctx.Constraints = gl.Exact(image.Pt(size, size))

				if *value {
					panel(ctx, accent, color.NRGBA{})

					return gl.Center.Layout(ctx, glyph(checkIcon, 15, rail))
				}

				panel(ctx, field, tint)

				return dims{Size: ctx.Constraints.Max}
			}), gl.Rigid(gap(9)), gl.Flexed(1, launcher.label(title, 13, ink, false)))
		})
	}
}

func (launcher *launcher) list(ctx contextUI, state *widget.List, count int, fn gl.ListElement) dims {
	list := material.List(launcher.theme, state)
	list.AnchorStrategy = material.Overlay
	list.Indicator.CornerRadius = 1
	list.Indicator.MinorWidth = 4
	list.Indicator.Color = edge
	list.Indicator.HoverColor = muted

	return list.Layout(ctx, count, fn)
}

func rgb(value uint32) color.NRGBA {
	return color.NRGBA{R: byte(value >> 16), G: byte(value >> 8), B: byte(value), A: 255}
}

func icon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}

	return ic
}

func glyph(ic *widget.Icon, sz unit.Dp, tint color.NRGBA) element {
	return func(ctx contextUI) dims {
		size := ctx.Dp(sz)
		ctx.Constraints = gl.Exact(image.Pt(size, size))

		return ic.Layout(ctx, tint)
	}
}

func gap(size unit.Dp) element {
	return gl.Spacer{Width: size, Height: size}.Layout
}

func row(ctx contextUI, children ...gl.FlexChild) dims {
	return (gl.Flex{Alignment: gl.Middle}).Layout(ctx, children...)
}

func col(ctx contextUI, children ...gl.FlexChild) dims {
	return (gl.Flex{Axis: gl.Vertical}).Layout(ctx, children...)
}

func fill(ctx contextUI, tint color.NRGBA) {
	paint.FillShape(ctx.Ops, tint, clip.Rect{Max: ctx.Constraints.Max}.Op())
}

func panel(ctx contextUI, bg, border color.NRGBA) {
	rect := image.Rectangle{Max: ctx.Constraints.Max}

	if border.A != 0 {
		paint.FillShape(ctx.Ops, border, clip.UniformRRect(rect, 2).Op(ctx.Ops))
		rect = rect.Inset(1)
	}

	paint.FillShape(ctx.Ops, bg, clip.UniformRRect(rect, 1).Op(ctx.Ops))
}

func fixed(ctx contextUI, height unit.Dp) contextUI {
	ctx.Constraints.Max.Y = ctx.Dp(height)
	ctx.Constraints.Min = ctx.Constraints.Max

	return ctx
}

func width(size unit.Dp, body element) element {
	return func(ctx contextUI) dims {
		ctx.Constraints.Max.X = min(ctx.Dp(size), ctx.Constraints.Max.X)
		ctx.Constraints.Min.X = ctx.Constraints.Max.X

		return body(ctx)
	}
}

func padded(horizontal, vertical unit.Dp, body element) element {
	return func(ctx contextUI) dims {
		return (gl.Inset{Left: horizontal, Right: horizontal, Top: vertical, Bottom: vertical}).Layout(ctx, body)
	}
}

func divider(ctx contextUI) dims {
	ctx.Constraints.Max.Y = 1
	fill(ctx, line)

	return dims{Size: ctx.Constraints.Max}
}

func handleWordDeletion(ctx contextUI, editor *widget.Editor) {
	if editor.ReadOnly || !ctx.Focused(editor) {
		return
	}

	// Gio v0.10.3 routes these keys to the editor but ignores them in its Ctrl shortcut handler.
	backward := key.Filter{Focus: editor, Name: key.NameDeleteBackward, Required: key.ModCtrl}
	forward := key.Filter{Focus: editor, Name: key.NameDeleteForward, Required: key.ModCtrl}

	for {
		input, ok := ctx.Event(backward, forward)
		if !ok {
			return
		}

		press := input.(key.Event)
		if press.State == key.Press {
			deleteEditorWord(editor, press.Name == key.NameDeleteBackward)
		}
	}
}

func deleteEditorWord(editor *widget.Editor, backward bool) {
	start, end := editor.Selection()
	if start == end {
		step, offset := 1, 0
		if backward {
			step, offset = -1, -1
		}

		text := []rune(editor.Text())
		seenWord := false

		for index := end + offset; index >= 0 && index < len(text); index += step {
			if unicode.IsSpace(text[index]) {
				if seenWord {
					break
				}
			} else {
				seenWord = true
			}

			end += step
		}

		if start == end {
			return
		}

		editor.SetCaret(start, end)
	}

	editor.Insert("")
}
