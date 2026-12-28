package main

import (
	"image"
	"testing"
)

func TestLens(test *testing.T) {
	sizes := []image.Point{image.Pt(1200, 504), image.Pt(280, 200), image.Pt(800, 600)}
	scales := []int{1, 2}

	for _, size := range sizes {
		rows := []int{0, size.Y / 2, size.Y - 1}

		for _, dpi := range scales {
			placement := fit(image.Rect(0, 0, 6000, 2520), size, size.Mul(dpi))

			for column := range size.X {
				for _, row := range rows {
					point := image.Pt(column, row)
					want, _ := placement.remote(point, true)

					detail := magnify(placement, want)
					if detail.box.Empty() || !detail.box.In(image.Rectangle{Max: placement.output}) || detail.dst.Empty() || !detail.dst.In(detail.box) || !detail.src.In(placement.src) || placement.pixel(point).In(detail.box) {
						test.Fatalf("bad lens at %v: %+v", point, detail)
					}

					got := detail.src.Min.Add(detail.target.Min.Sub(detail.dst.Min).Div(detail.target.Dx()))

					if got != want {
						test.Fatalf("marked %v instead of %v", got, want)
					}
				}
			}
		}
	}

	placement := fit(image.Rect(0, 0, 6000, 2520), image.Pt(800, 600), image.Pt(800, 600))

	var pick selection

	pick.move(placement, image.Point{})

	_, detail := pick.overlay(placement)
	if !detail.box.Empty() {
		test.Fatal("lens in letterbox")
	}

	if !magnify(layout{}, image.Point{}).box.Empty() {
		test.Fatal("lens on minimized window")
	}
}

func TestSnapCurrent(test *testing.T) {
	src := image.Rect(0, 1080, 3440, 2520)

	limits := []image.Point{image.Pt(2200, 1400), image.Pt(620, 315), image.Pt(540, 200)}

	for _, limit := range limits {
		size := windowSize(src, limit)
		if size.X > limit.X || size.Y > limit.Y || size != windowSize(src, size) || size != fit(src, size, size).dst.Size() {
			test.Fatalf("%v -> %v", limit, size)
		}
	}
}
