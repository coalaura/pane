package main

import (
	"image"
	"testing"
)

func TestPixelCrop(test *testing.T) {
	bounds := image.Rect(0, 0, 6000, 2520)

	scales := []int{1, 2}

	for _, dpi := range scales {
		size := image.Pt(1200, 504)
		placement := fit(bounds, size, size.Mul(dpi))

		var pick selection

		pick.begin(placement, image.Pt(0, 216))
		pick.finish(placement, image.Pt(687, 503))

		if !pick.reviewing {
			test.Fatal("missing review")
		}

		// The mouse can reach 3437 or 3442 at this scale. Choose 3439.
		pick.adjust(0xff53, bounds)
		pick.adjust(0xff53, bounds)
		pick.move(placement, image.Pt(700, 300))

		if pick.active != image.Pt(3439, 2519) {
			test.Fatal(pick.active)
		}

		pick.adjust(0xff09, bounds)
		pick.adjust(0xff52, bounds)
		pick.adjust(0xff52, bounds)

		crop := describe(pick.rect())
		if crop != "3440x1440+0+1080" {
			test.Fatal(crop)
		}

		windows := []image.Point{size, image.Pt(900, 600)}

		for _, window := range windows {
			_, detail := pick.overlay(fit(bounds, window, window.Mul(dpi)))

			got := detail.src.Min.Add(detail.target.Min.Sub(detail.dst.Min).Div(detail.target.Dx()))
			if got != pick.active {
				test.Fatalf("lens %v, want %v", got, pick.active)
			}
		}
	}
}

func TestSelectionEdges(test *testing.T) {
	bounds := image.Rect(0, 0, 6000, 2520)
	placement := fit(bounds, image.Pt(1200, 504), image.Pt(1200, 504))

	var pick selection

	point := image.Pt(1199, 503)

	pick.move(placement, point)
	pick.adjust(0xff51, bounds)
	pick.begin(placement, point)

	if pick.anchor != image.Pt(5998, 2519) {
		test.Fatal(pick.anchor)
	}

	pick.move(placement, image.Point{})
	pick.adjust(0xff52, bounds)
	pick.adjust(0xff51, bounds)
	pick.adjust(0xff54, bounds)
	pick.finish(placement, image.Point{})

	if pick.active != image.Pt(0, 1) || !pick.reviewing {
		test.Fatal(pick)
	}

	pick.adjust(0xff09, bounds)
	pick.adjust(0xff54, bounds)
	pick.adjust(0xff53, bounds)
	pick.adjust(0xff53, bounds)

	if pick.active != image.Pt(5999, 2519) {
		test.Fatal(pick)
	}

	pick.begin(placement, point)
	pick.finish(placement, point)

	if pick.reviewing || pick.dragging {
		test.Fatal("click accepted")
	}
}

func TestLocalSelectionRepeat(test *testing.T) {
	view := viewer{pressed: map[uint32]uint32{}}

	keys := []uint32{0xff0d, 0xff8d, 0xff09, 0xff51, 0xff52, 0xff53, 0xff54, 0xff1b}

	for _, key := range keys {
		if !view.localRepeat(key) {
			test.Fatal("unpaired repeat", key)
		}

		view.pressed[key] = key

		if view.localRepeat(key) {
			test.Fatal("suppressed remote repeat", key)
		}
	}
}
