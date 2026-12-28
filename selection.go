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

func (s *selection) move(l layout, p image.Point) {
	if s.reviewing || (s.visible && p == s.pointer) {
		return
	}

	s.pointer = p
	s.active, s.visible = l.remote(p, s.dragging)
}

func (s *selection) begin(l layout, p image.Point) bool {
	_, ok := l.remote(p, false)
	if !ok {
		return false
	}

	if s.reviewing {
		*s = selection{}
	}

	s.move(l, p)
	s.anchor = s.active
	s.dragging = true

	return true
}

func (s *selection) finish(l layout, p image.Point) {
	if !s.dragging {
		return
	}

	s.move(l, p)
	s.dragging = false
	s.reviewing = s.valid()
}

func (s selection) rect() image.Rectangle {
	return inclusive(s.anchor, s.active)
}

func (s selection) valid() bool {
	r := s.rect()
	return r.Dx() > 4 && r.Dy() > 4
}

func (s *selection) adjust(key uint32, bounds image.Rectangle) bool {
	if !s.visible {
		return false
	}

	switch key {
	case 0xff51:
		s.active.X--
	case 0xff52:
		s.active.Y--
	case 0xff53:
		s.active.X++
	case 0xff54:
		s.active.Y++
	case 0xff09:
		if !s.reviewing {
			return false
		}

		previous := s.active
		s.active = s.anchor
		s.anchor = previous
	default:
		return false
	}

	s.active.X = max(bounds.Min.X, min(bounds.Max.X-1, s.active.X))
	s.active.Y = max(bounds.Min.Y, min(bounds.Max.Y-1, s.active.Y))

	return true
}

func (s selection) title() string {
	if s.reviewing {
		hint := "Enter apply"

		if !s.valid() {
			hint = "Minimum 5x5"
		}

		return fmt.Sprintf("pane   |   %s   |   (%d,%d)   Arrows 1px   Tab corner   %s   Esc cancel", describe(s.rect()), s.active.X, s.active.Y, hint)
	}

	return "pane   |   Drag to select   |   Arrows adjust   Esc cancel"
}

func (v *viewer) selectionKey(key uint32, repeat bool) error {
	if repeat && (key < 0xff51 || key > 0xff54) {
		return nil
	}

	if key == 0xff0d || key == 0xff8d {
		if v.pick.reviewing && v.pick.valid() {
			return v.acceptCrop(v.pick.rect())
		}

		return nil
	}

	if v.pick.adjust(key, v.c.bounds) && v.pick.reviewing {
		v.title(v.pick.title())
	}

	return nil
}

func (v *viewer) finishSelection(l layout, p image.Point) {
	v.pick.finish(l, p)

	if v.pick.reviewing {
		v.title(v.pick.title())
	}
}

func (l layout) project(p image.Point) image.Point {
	offset := p.Sub(l.src.Min)
	return l.dst.Min.Add(image.Pt(outputPixel(offset.X, l.src.Dx(), l.dst.Dx()), outputPixel(offset.Y, l.src.Dy(), l.dst.Dy())))
}

func (s selection) overlay(l layout) (image.Rectangle, lens) {
	if !s.visible || l.dst.Empty() {
		return image.Rectangle{}, lens{}
	}

	var box image.Rectangle

	if s.dragging || s.reviewing {
		box = inclusive(l.project(s.anchor), l.project(s.active))
	}

	return box, magnify(l, s.active)
}

// A selection key can keep repeating after selection ends.
func (v *viewer) localRepeat(key uint32) bool {
	switch key {
	case 0xff09, 0xff0d, 0xff8d, 0xff51, 0xff52, 0xff53, 0xff54, 0xff1b:
		_, sent := v.pressed[key]
		return !sent
	}

	return false
}
