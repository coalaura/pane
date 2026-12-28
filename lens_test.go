package main

import (
	"image"
	"testing"
)

func TestLens(t *testing.T) {
	sizes := []image.Point{image.Pt(1200, 504), image.Pt(280, 200), image.Pt(800, 600)}
	scales := []int{1, 2}

	for _, size := range sizes {
		rows := []int{0, size.Y / 2, size.Y - 1}

		for _, dpi := range scales {
			l := fit(image.Rect(0, 0, 6000, 2520), size, size.Mul(dpi))

			for x := range size.X {
				for _, y := range rows {
					p := image.Pt(x, y)
					want, _ := l.remote(p, true)

					m := magnify(l, want)
					if m.box.Empty() || !m.box.In(image.Rectangle{Max: l.output}) || m.dst.Empty() || !m.dst.In(m.box) || !m.src.In(l.src) || l.pixel(p).In(m.box) {
						t.Fatalf("bad lens at %v: %+v", p, m)
					}

					got := m.src.Min.Add(m.target.Min.Sub(m.dst.Min).Div(m.target.Dx()))

					if got != want {
						t.Fatalf("marked %v instead of %v", got, want)
					}
				}
			}
		}
	}

	l := fit(image.Rect(0, 0, 6000, 2520), image.Pt(800, 600), image.Pt(800, 600))

	var pick selection

	pick.move(l, image.Point{})

	_, m := pick.overlay(l)
	if !m.box.Empty() {
		t.Fatal("lens in letterbox")
	}

	if !magnify(layout{}, image.Point{}).box.Empty() {
		t.Fatal("lens on minimized window")
	}
}

func TestSnapCurrent(t *testing.T) {
	src := image.Rect(0, 1080, 3440, 2520)

	limits := []image.Point{image.Pt(2200, 1400), image.Pt(620, 315), image.Pt(540, 200)}

	for _, limit := range limits {
		size := windowSize(src, limit)
		if size.X > limit.X || size.Y > limit.Y || size != windowSize(src, size) || size != fit(src, size, size).dst.Size() {
			t.Fatalf("%v -> %v", limit, size)
		}
	}
}
