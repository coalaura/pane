package main

import (
	"fmt"
	"image"
	"image/color"
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	gl "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Positions in the diagram are edges, not pixel centers. Map both corners
// independently so touching displays share an edge at fractional scales.
type projection struct {
	desktop, canvas image.Rectangle
}

type cropMap struct {
	held, moved bool
	id          pointer.ID
	start       image.Point
	original    image.Rectangle
	corner      int
}

func (mapping projection) project(point image.Point) image.Point {
	return mapping.canvas.Min.Add(image.Pt(scaleEdge(point.X, mapping.desktop.Dx(), mapping.canvas.Dx()), scaleEdge(point.Y, mapping.desktop.Dy(), mapping.canvas.Dy())))
}

func (mapping projection) rect(rect image.Rectangle) image.Rectangle {
	return image.Rectangle{Min: mapping.project(rect.Min), Max: mapping.project(rect.Max)}
}

func (mapping projection) delta(movement image.Point) image.Point {
	return image.Pt(scaleEdge(movement.X, mapping.canvas.Dx(), mapping.desktop.Dx()), scaleEdge(movement.Y, mapping.canvas.Dy(), mapping.desktop.Dy()))
}

// Use the original rectangle for every motion event, avoiding cumulative
// rounding and preserving the exact size during a move.
func (drag cropMap) drag(mapping projection, point image.Point) image.Rectangle {
	crop := drag.original
	delta := mapping.delta(point.Sub(drag.start))
	limit := mapping.desktop.Max

	if drag.corner >= 0 {
		if drag.corner == 0 || drag.corner == 3 {
			crop.Min.X = max(0, min(crop.Max.X-1, crop.Min.X+delta.X))
		} else {
			crop.Max.X = min(limit.X, max(crop.Min.X+1, crop.Max.X+delta.X))
		}

		if drag.corner < 2 {
			crop.Min.Y = max(0, min(crop.Max.Y-1, crop.Min.Y+delta.Y))
		} else {
			crop.Max.Y = min(limit.Y, max(crop.Min.Y+1, crop.Max.Y+delta.Y))
		}

		return crop
	}

	if !crop.Empty() && drag.start.In(mapping.rect(crop)) {
		delta.X = max(-crop.Min.X, min(delta.X, limit.X-crop.Max.X))
		delta.Y = max(-crop.Min.Y, min(delta.Y, limit.Y-crop.Max.Y))

		return crop.Add(delta)
	}

	start := mapping.delta(drag.start.Sub(mapping.canvas.Min))
	end := mapping.delta(point.Sub(mapping.canvas.Min))
	return image.Rect(start.X, start.Y, end.X, end.Y).Intersect(mapping.desktop)
}

func (launcher *launcher) setCrop(crop image.Rectangle) {
	if crop.Empty() {
		return
	}

	launcher.mode = 2

	values := []int{crop.Dx(), crop.Dy(), crop.Min.X, crop.Min.Y}

	for index, value := range values {
		launcher.crop[index].SetText(strconv.Itoa(value))
	}

	launcher.status = ""
}

func (launcher *launcher) desktop() *desktopLayout {
	draft, _ := launcher.collect(true)
	return draft.Desktop
}

func (launcher *launcher) mapInput(ctx contextUI, mapping projection, screens []image.Rectangle, crop image.Rectangle) {
	drag := &launcher.preview
	hit := ctx.Dp(8)

	for {
		ev, ok := ctx.Event(pointer.Filter{Target: drag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}

		pointerEvent := ev.(pointer.Event)
		pos := pointerEvent.Position.Round()

		if drag.held && pointerEvent.PointerID != drag.id {
			continue
		}

		switch pointerEvent.Kind {
		case pointer.Press:
			if drag.held || !pos.In(mapping.canvas.Inset(-hit)) || pointerEvent.Source == pointer.Mouse && !pointerEvent.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}

			launcher.cursorOpen = false
			*drag = cropMap{held: true, start: pos, id: pointerEvent.PointerID, original: crop, corner: -1}

			if !crop.Empty() {
				for index, corner := range corners(mapping.rect(crop)) {
					if pos.In(image.Rectangle{Min: corner, Max: corner}.Inset(-hit)) {
						drag.corner = index

						break
					}
				}
			}

			ctx.Execute(pointer.GrabCmd{Tag: drag, ID: drag.id})
		case pointer.Cancel:
			drag.held = false
		case pointer.Drag, pointer.Release:
			if !drag.held {
				continue
			}

			diff := pos.Sub(drag.start)

			drag.moved = drag.moved || max(diff.X, -diff.X, diff.Y, -diff.Y) >= ctx.Dp(2)
			if drag.moved {
				launcher.setCrop(drag.drag(mapping, pos))
			} else if pointerEvent.Kind == pointer.Release {
				for _, screen := range screens {
					if pos.In(mapping.rect(screen)) {
						launcher.setCrop(screen)

						break
					}
				}
			}

			if pointerEvent.Kind == pointer.Release {
				drag.held = false
			}

			ctx.Execute(op.InvalidateCmd{})
		}
	}

	event.Op(ctx.Ops, drag)
	pointer.CursorCrosshair.Add(ctx.Ops)
}

func (launcher *launcher) cropDiagram(ctx contextUI) dims {
	ctx = fixed(ctx, 184)

	area := image.Rectangle{Max: ctx.Constraints.Max}
	defer clip.Rect(area).Push(ctx.Ops).Pop()

	panel(ctx, rail, line)

	if !launcher.cfg.HideGrid {
		step := max(1, ctx.Dp(12))

		for row := step / 2; row < area.Dy(); row += step {
			for column := step / 2; column < area.Dx(); column += step {
				block(ctx, image.Rect(column, row, column+1, row+1), line)
			}
		}
	}

	desktop := launcher.desktop()

	bounds := desktop.bounds()
	if bounds.Empty() {
		positioned(ctx, area.Inset(ctx.Dp(10)), gl.Center, launcher.paragraph("Detect displays or connect once to preview this desktop.", 13, muted))

		return dims{Size: area.Size()}
	}

	inner := area.Inset(ctx.Dp(19))
	inset := min(ctx.Dp(84), inner.Dx()/6)

	inner.Min.X += inset
	inner.Max.X -= inset

	view := fit(bounds, inner.Size(), inner.Size()).dst.Add(inner.Min)
	mapping := projection{bounds, view}

	screens := desktop.screens()
	if len(screens) == 0 {
		screens = []image.Rectangle{bounds}
	}

	current := func() image.Rectangle {
		if launcher.mode != 2 {
			return image.Rectangle{}
		}

		draft, _ := launcher.profile()

		crop, err := parseCrop(draft.Crop, bounds)
		if err != nil {
			return image.Rectangle{}
		}

		return crop
	}

	launcher.mapInput(ctx, mapping, screens, current())

	for index, screen := range screens {
		screenArea := mapping.rect(screen)
		block(ctx, screenArea, rgb(0x525d70))
		block(ctx, screenArea.Inset(1), rgb(0x1c212b))

		if screenArea.Dx() > ctx.Dp(28) && screenArea.Dy() > ctx.Dp(18) {
			positioned(ctx, screenArea, gl.Center, launcher.label(fmt.Sprintf("%02d", index+1), 12, muted, false))
		}
	}

	crop := current()

	if !crop.Empty() {
		cropArea := mapping.rect(crop)
		block(ctx, cropArea, accent)
		block(ctx, cropArea.Inset(max(1, ctx.Dp(1))), selected)

		if cropArea.Dx() > ctx.Dp(103) && cropArea.Dy() > ctx.Dp(20) {
			positioned(ctx, cropArea, gl.Center, launcher.label(fmt.Sprintf("%d × %d", crop.Dx(), crop.Dy()), 14, rgb(0xc5d8ff), false))
		}

		pointerArea(ctx, cropArea, pointer.CursorGrab)

		for index, corner := range corners(cropArea) {
			point := image.Rectangle{Min: corner, Max: corner}
			block(ctx, point.Inset(-ctx.Dp(3)), accent)
			cur := pointer.CursorNorthWestSouthEastResize

			if index%2 != 0 {
				cur = pointer.CursorNorthEastSouthWestResize
			}

			pointerArea(ctx, point.Inset(-ctx.Dp(8)), cur)
		}
	}

	positioned(ctx, area.Inset(ctx.Dp(10)), gl.NW, launcher.label(fmt.Sprintf("%d × %d", desktop.Width, desktop.Height), 11, muted, false))

	if launcher.mode == 2 {
		reset := launcher.button("reset", "Reset", resetIcon, plain, func() {
			savedCrop, err := parseCrop(launcher.initial.Crop, bounds)
			if err != nil || launcher.initial.Crop == "" || !sameTarget(launcher.initial, launcher.target) {
				launcher.mode = 0
				if launcher.initial.Select {
					launcher.mode = 1
				}

				return
			}

			launcher.setCrop(savedCrop)
		})

		positioned(ctx, area.Inset(1), gl.SE, width(82, reset))
	}

	return dims{Size: area.Size()}
}

func scaleEdge(edge, from, to int) int {
	scaled := int64(edge) * int64(to)
	if scaled < 0 {
		return -scaleEdge(-edge, from, to)
	}

	return int((scaled + int64(from)/2) / int64(from))
}

func corners(rect image.Rectangle) [4]image.Point {
	return [4]image.Point{rect.Min, {X: rect.Max.X, Y: rect.Min.Y}, rect.Max, {X: rect.Min.X, Y: rect.Max.Y}}
}

func block(ctx contextUI, rect image.Rectangle, tint color.NRGBA) {
	if !rect.Empty() {
		paint.FillShape(ctx.Ops, tint, clip.Rect(rect).Op())
	}
}

func positioned(ctx contextUI, rect image.Rectangle, align gl.Direction, body element) {
	if rect.Empty() {
		return
	}

	defer op.Offset(rect.Min).Push(ctx.Ops).Pop()
	ctx.Constraints = gl.Exact(rect.Size())
	align.Layout(ctx, body)
}

func pointerArea(ctx contextUI, rect image.Rectangle, cursor pointer.Cursor) {
	defer clip.Rect(rect).Push(ctx.Ops).Pop()
	cursor.Add(ctx.Ops)
}
