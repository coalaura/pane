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
	src, dst, strip image.Rectangle
	window, output  image.Point
}

var geometry = regexp.MustCompile(`^([0-9]{1,5})x([0-9]{1,5})\+([0-9]{1,5})\+([0-9]{1,5})$`)

func (placement layout) pixel(point image.Point) image.Point {
	column := outputPixel(point.X, placement.window.X, placement.output.X)
	row := outputPixel(point.Y, placement.window.Y, placement.output.Y)

	return image.Pt(column, row)
}

func (placement layout) desktopHeight() int {
	return placement.output.Y - placement.strip.Dy()
}

func (placement layout) remote(point image.Point, drag bool) (image.Point, bool) {
	if placement.dst.Empty() || (!drag && !placement.pixel(point).In(placement.dst)) {
		return image.Point{}, false
	}

	column := remoteAxis(point.X, placement.dst.Min.X, placement.dst.Max.X, placement.output.X, placement.window.X, placement.src.Dx())
	row := remoteAxis(point.Y, placement.dst.Min.Y, placement.dst.Max.Y, placement.output.Y, placement.window.Y, placement.src.Dy())

	return placement.src.Min.Add(image.Pt(column, row)), true
}

func parseCrop(text string, bounds image.Rectangle) (image.Rectangle, error) {
	if text == "" {
		return bounds, nil
	}

	matches := geometry.FindStringSubmatch(text)
	if matches == nil {
		return image.Rectangle{}, fmt.Errorf("expected WIDTHxHEIGHT+X+Y, got %q", text)
	}

	var coordinates [4]int

	for index := range coordinates {
		coordinates[index], _ = strconv.Atoi(matches[index+1])
	}

	width := coordinates[0]
	height := coordinates[1]
	left := coordinates[2]
	top := coordinates[3]

	rect := image.Rect(left, top, left+width, top+height)
	if rect.Empty() || !rect.In(bounds) {
		return rect, fmt.Errorf("crop %s outside %dx%d desktop", text, bounds.Dx(), bounds.Dy())
	}

	return rect, nil
}

func describe(rect image.Rectangle) string {
	return fmt.Sprintf("%dx%d+%d+%d", rect.Dx(), rect.Dy(), rect.Min.X, rect.Min.Y)
}

func fit(src image.Rectangle, window, output image.Point) layout {
	return fitDesktop(src, window, output, 0)
}

func fitDesktop(src image.Rectangle, window, output image.Point, stripHeight int) layout {
	strip := image.Rect(0, output.Y-stripHeight, output.X, output.Y)
	placement := layout{src: src, window: window, output: output, strip: strip}

	height := placement.desktopHeight()
	if src.Empty() || window.X <= 0 || window.Y <= 0 || output.X <= 0 || height <= 0 {
		return placement
	}

	width := output.X

	if int64(width)*int64(src.Dy()) > int64(height)*int64(src.Dx()) {
		width = max(1, (height*src.Dx()+src.Dy()/2)/src.Dy())
	} else {
		height = max(1, (width*src.Dy()+src.Dx()/2)/src.Dx())
	}

	left := (output.X - width) / 2
	top := (placement.desktopHeight() - height) / 2

	placement.dst = image.Rect(left, top, left+width, top+height)

	return placement
}

// Sample the center of the logical pixel.
func outputPixel(position, window, output int) int {
	if position < 0 {
		return -1
	}

	return int((2*int64(position) + 1) * int64(output) / (2 * int64(window)))
}

// Snap the outermost pixels to the edges so downscaled corners stay reachable.
func remoteAxis(position, lo, hi, output, window, source int) int {
	first := (2*lo*window + output - 1) / (2 * output)
	end := (2*hi*window + output - 1) / (2 * output)

	if end-first <= 1 {
		return source / 2
	}

	if position <= first {
		return 0
	}

	if position >= end-1 {
		return source - 1
	}

	offset := (2*int64(position)+1)*int64(output) - 2*int64(lo)*int64(window)
	span := 2 * int64(hi-lo) * int64(window)
	return int(offset * int64(source) / span)
}

// Rounding down on the first pass can change which axis limits the fit.
func windowSize(src image.Rectangle, limit image.Point) image.Point {
	size := fit(src, limit, limit).dst.Size()
	return fit(src, size, size).dst.Size()
}
