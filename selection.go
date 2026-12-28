package main

import (
	"fmt"
	"image"
)

// Store corners in framebuffer pixels for single-pixel adjustments at any zoom.
type selection struct {
	anchor, active               image.Point
	pointer                      image.Point
	visible, dragging, reviewing bool
}

func (pick *selection) move(placement layout, point image.Point) {
	if pick.reviewing || (pick.visible && point == pick.pointer) {
		return
	}

	pick.pointer = point
	pick.active, pick.visible = placement.remote(point, pick.dragging)
}

func (pick *selection) begin(placement layout, point image.Point) bool {
	_, ok := placement.remote(point, false)
	if !ok {
		return false
	}

	if pick.reviewing {
		*pick = selection{}
	}

	pick.move(placement, point)
	pick.anchor = pick.active
	pick.dragging = true

	return true
}

func (pick *selection) finish(placement layout, point image.Point) {
	if !pick.dragging {
		return
	}

	pick.move(placement, point)
	pick.dragging = false
	pick.reviewing = pick.valid()
}

func (pick selection) rect() image.Rectangle {
	return inclusive(pick.anchor, pick.active)
}

func (pick selection) valid() bool {
	rect := pick.rect()
	return rect.Dx() > 4 && rect.Dy() > 4
}

func (pick *selection) adjust(key uint32, bounds image.Rectangle) bool {
	if !pick.visible {
		return false
	}

	switch key {
	case 0xff51:
		pick.active.X--
	case 0xff52:
		pick.active.Y--
	case 0xff53:
		pick.active.X++
	case 0xff54:
		pick.active.Y++
	case 0xff09:
		if !pick.reviewing {
			return false
		}

		previous := pick.active
		pick.active = pick.anchor
		pick.anchor = previous
	default:
		return false
	}

	pick.active.X = max(bounds.Min.X, min(bounds.Max.X-1, pick.active.X))
	pick.active.Y = max(bounds.Min.Y, min(bounds.Max.Y-1, pick.active.Y))

	return true
}

func (pick selection) title() string {
	if pick.reviewing {
		hint := "Enter apply"

		if !pick.valid() {
			hint = "Minimum 5x5"
		}

		return fmt.Sprintf("pane   |   %s   |   (%d,%d)   Arrows 1px   Tab corner   %s   Esc cancel", describe(pick.rect()), pick.active.X, pick.active.Y, hint)
	}

	return "pane   |   Drag to select   |   Arrows adjust   Esc cancel"
}

func (view *viewer) selectionKey(key uint32, repeat bool) error {
	if repeat && (key < 0xff51 || key > 0xff54) {
		return nil
	}

	if key == 0xff0d || key == 0xff8d {
		if view.pick.reviewing && view.pick.valid() {
			return view.acceptCrop(view.pick.rect())
		}

		return nil
	}

	if view.pick.adjust(key, view.server.bounds) && view.pick.reviewing {
		view.title(view.pick.title())
	}

	return nil
}

func (view *viewer) finishSelection(placement layout, point image.Point) {
	view.pick.finish(placement, point)

	if view.pick.reviewing {
		view.title(view.pick.title())
	}
}

func (placement layout) project(point image.Point) image.Point {
	offset := point.Sub(placement.src.Min)
	return placement.dst.Min.Add(image.Pt(outputPixel(offset.X, placement.src.Dx(), placement.dst.Dx()), outputPixel(offset.Y, placement.src.Dy(), placement.dst.Dy())))
}

func (pick selection) overlay(placement layout) (image.Rectangle, lens) {
	if !pick.visible || placement.dst.Empty() {
		return image.Rectangle{}, lens{}
	}

	var box image.Rectangle

	if pick.dragging || pick.reviewing {
		box = inclusive(placement.project(pick.anchor), placement.project(pick.active))
	}

	return box, magnify(placement, pick.active)
}

// A selection key can keep repeating after selection ends.
func (view *viewer) localRepeat(key uint32) bool {
	switch key {
	case 0xff09, 0xff0d, 0xff8d, 0xff51, 0xff52, 0xff53, 0xff54, 0xff1b:
		_, sent := view.pressed[key]
		return !sent
	}

	return false
}
