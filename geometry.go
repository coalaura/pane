package main

import (
	"fmt"
	"image"
	"regexp"
	"strconv"
)

const (
	defaultWidth  = 1200
	defaultHeight = 760
)

// Layout is in renderer pixels. SDL input arrives in window coordinates.
type layout struct {
	src, dst       image.Rectangle
	window, output image.Point
}

var geometry = regexp.MustCompile(`^([0-9]{1,5})x([0-9]{1,5})\+([0-9]{1,5})\+([0-9]{1,5})$`)

func (l layout) pixel(p image.Point) image.Point {
	x := outputPixel(p.X, l.window.X, l.output.X)
	y := outputPixel(p.Y, l.window.Y, l.output.Y)

	return image.Pt(x, y)
}

func (l layout) remote(p image.Point, drag bool) (image.Point, bool) {
	if l.dst.Empty() || (!drag && !l.pixel(p).In(l.dst)) {
		return image.Point{}, false
	}

	x := remoteAxis(p.X, l.dst.Min.X, l.dst.Max.X, l.output.X, l.window.X, l.src.Dx())
	y := remoteAxis(p.Y, l.dst.Min.Y, l.dst.Max.Y, l.output.Y, l.window.Y, l.src.Dy())

	return l.src.Min.Add(image.Pt(x, y)), true
}

func parseCrop(s string, bounds image.Rectangle) (image.Rectangle, error) {
	if s == "" {
		return bounds, nil
	}

	m := geometry.FindStringSubmatch(s)
	if m == nil {
		return image.Rectangle{}, fmt.Errorf("expected WIDTHxHEIGHT+X+Y, got %q", s)
	}

	var v [4]int

	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}

	w := v[0]
	h := v[1]
	x := v[2]
	y := v[3]

	r := image.Rect(x, y, x+w, y+h)
	if r.Empty() || !r.In(bounds) {
		return r, fmt.Errorf("crop %s outside %dx%d desktop", s, bounds.Dx(), bounds.Dy())
	}

	return r, nil
}

func describe(r image.Rectangle) string {
	return fmt.Sprintf("%dx%d+%d+%d", r.Dx(), r.Dy(), r.Min.X, r.Min.Y)
}

func fit(src image.Rectangle, window, output image.Point) layout {
	l := layout{src: src, window: window, output: output}

	if src.Empty() || window.X <= 0 || window.Y <= 0 || output.X <= 0 || output.Y <= 0 {
		return l
	}

	w := output.X
	h := output.Y

	if int64(w)*int64(src.Dy()) > int64(h)*int64(src.Dx()) {
		w = max(1, (h*src.Dx()+src.Dy()/2)/src.Dy())
	} else {
		h = max(1, (w*src.Dy()+src.Dx()/2)/src.Dx())
	}

	x := (output.X - w) / 2
	y := (output.Y - h) / 2

	l.dst = image.Rect(x, y, x+w, y+h)

	return l
}

// Sample the center of the logical pixel.
func outputPixel(x, window, output int) int {
	if x < 0 {
		return -1
	}

	return int((2*int64(x) + 1) * int64(output) / (2 * int64(window)))
}

// Snap the outermost pixels to the edges so downscaled corners stay reachable.
func remoteAxis(x, lo, hi, output, window, source int) int {
	first := (2*lo*window + output - 1) / (2 * output)
	end := (2*hi*window + output - 1) / (2 * output)

	if end-first <= 1 {
		return source / 2
	}

	if x <= first {
		return 0
	}

	if x >= end-1 {
		return source - 1
	}

	position := (2*int64(x)+1)*int64(output) - 2*int64(lo)*int64(window)
	span := 2 * int64(hi-lo) * int64(window)
	return int(position * int64(source) / span)
}

// Rounding down on the first pass can change which axis limits the fit.
func windowSize(src image.Rectangle, limit image.Point) image.Point {
	size := fit(src, limit, limit).dst.Size()
	return fit(src, size, size).dst.Size()
}
