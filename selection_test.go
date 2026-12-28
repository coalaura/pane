package main

import (
	"image"
	"testing"
)

func TestPixelCrop(t *testing.T) {
	bounds := image.Rect(0, 0, 6000, 2520)

	scales := []int{1, 2}

	for _, dpi := range scales {
		size := image.Pt(1200, 504)
		l := fit(bounds, size, size.Mul(dpi))

		var s selection

		s.begin(l, image.Pt(0, 216))
		s.finish(l, image.Pt(687, 503))

		if !s.reviewing {
			t.Fatal("missing review")
		}

		// The mouse can reach 3437 or 3442 at this scale. Choose 3439.
		s.adjust(0xff53, bounds)
		s.adjust(0xff53, bounds)
		s.move(l, image.Pt(700, 300))

		if s.active != image.Pt(3439, 2519) {
			t.Fatal(s.active)
		}

		s.adjust(0xff09, bounds)
		s.adjust(0xff52, bounds)
		s.adjust(0xff52, bounds)

		crop := describe(s.rect())
		if crop != "3440x1440+0+1080" {
			t.Fatal(crop)
		}

		windows := []image.Point{size, image.Pt(900, 600)}

		for _, window := range windows {
			_, m := s.overlay(fit(bounds, window, window.Mul(dpi)))

			got := m.src.Min.Add(m.target.Min.Sub(m.dst.Min).Div(m.target.Dx()))
			if got != s.active {
				t.Fatalf("lens %v, want %v", got, s.active)
			}
		}
	}
}

func TestSelectionEdges(t *testing.T) {
	b := image.Rect(0, 0, 6000, 2520)
	l := fit(b, image.Pt(1200, 504), image.Pt(1200, 504))

	var s selection

	p := image.Pt(1199, 503)

	s.move(l, p)
	s.adjust(0xff51, b)
	s.begin(l, p)

	if s.anchor != image.Pt(5998, 2519) {
		t.Fatal(s.anchor)
	}

	s.move(l, image.Point{})
	s.adjust(0xff52, b)
	s.adjust(0xff51, b)
	s.adjust(0xff54, b)
	s.finish(l, image.Point{})

	if s.active != image.Pt(0, 1) || !s.reviewing {
		t.Fatal(s)
	}

	s.adjust(0xff09, b)
	s.adjust(0xff54, b)
	s.adjust(0xff53, b)
	s.adjust(0xff53, b)

	if s.active != image.Pt(5999, 2519) {
		t.Fatal(s)
	}

	s.begin(l, p)
	s.finish(l, p)

	if s.reviewing || s.dragging {
		t.Fatal("click accepted")
	}
}

func TestLocalSelectionRepeat(t *testing.T) {
	v := viewer{pressed: map[uint32]uint32{}}

	keys := []uint32{0xff0d, 0xff8d, 0xff09, 0xff51, 0xff52, 0xff53, 0xff54, 0xff1b}

	for _, key := range keys {
		if !v.localRepeat(key) {
			t.Fatal("unpaired repeat", key)
		}

		v.pressed[key] = key

		if v.localRepeat(key) {
			t.Fatal("suppressed remote repeat", key)
		}
	}
}
