package main

import (
	"image"
	"testing"
)

type windowSizeCase struct {
	src  image.Rectangle
	want image.Point
}

func TestWindowSize(test *testing.T) {
	limit := image.Pt(defaultWidth, defaultHeight)

	cases := []windowSizeCase{
		{image.Rect(0, 1080, 3440, 2520), image.Pt(1199, 502)},
		{image.Rect(0, 0, 6000, 2520), image.Pt(1200, 504)},
		{image.Rect(0, 0, 1920, 1080), image.Pt(1200, 675)},
		{image.Rect(0, 0, 1080, 1920), image.Pt(428, 760)},
		{image.Rect(10, 20, 110, 120), image.Pt(760, 760)},
	}

	for _, tc := range cases {
		got := windowSize(tc.src, limit)
		if got != tc.want {
			test.Errorf("%v: got %v, want %v", tc.src, got, tc.want)
		}
	}

	bounds := []image.Point{limit, image.Pt(1184, 721)}

	for _, bound := range bounds {
		for width := 1; width <= 6000; width++ {
			sources := []image.Rectangle{image.Rect(0, 0, width, 1440), image.Rect(0, 0, 3440, width)}

			for _, src := range sources {
				size := windowSize(src, bound)
				if size.X < 1 || size.Y < 1 || size.X > bound.X || size.Y > bound.Y || fit(src, size, size).dst.Size() != size {
					test.Fatalf("invalid fit %v for %v inside %v", size, src, bound)
				}
			}
		}
	}
}
