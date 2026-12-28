package main

import (
	"image"
	"testing"
)

func TestShortcutModes(test *testing.T) {
	var view viewer

	if view.shortcutMode(false) != viewHints || view.shortcutMode(true) != fullscreenHints {
		test.Fatal("missing viewer shortcuts")
	}

	view.selecting = true
	if view.shortcutMode(false) != selectHints || view.shortcutMode(true) != selectFullscreenHints {
		test.Fatal("missing selection shortcuts")
	}

	view.pick = selection{active: image.Pt(4, 4), reviewing: true}

	if view.shortcutMode(false) != reviewHints || view.shortcutMode(true) != reviewFullscreenHints {
		test.Fatal("missing valid crop shortcuts")
	}

	view.pick.active.X--

	if view.shortcutMode(false) != smallCropHints || view.shortcutMode(true) != smallCropFullscreenHints {
		test.Fatal("missing minimum crop hint")
	}
}

func TestShortcutStripFitsAbovePointerBoundary(test *testing.T) {
	var strip shortcutStrip

	err := strip.initFont()
	if err != nil {
		test.Fatal(err)
	}

	bounds := image.Pt(270, 640)
	textSize := 2 * shortcutTextSize
	source := image.Rect(10, 20, 230, 420)

	output := strip.windowSize(source, bounds.Mul(2), textSize)
	height := strip.height(output.X, textSize)

	if height <= 2*textSize || output.X > 2*bounds.X || output.Y > 2*bounds.Y {
		test.Fatalf("expected a wrapped strip within %v, got %v with strip height %d", bounds.Mul(2), output, height)
	}

	// At 2x DPI the first logical pixel of the strip must not reach the remote.
	placement := fitDesktop(source, output.Div(2), output, height)
	bottom := (placement.dst.Max.Y - 1) / 2
	right := (placement.dst.Max.X - 1) / 2

	point, ok := placement.remote(image.Pt(right, bottom), false)
	if !ok || point != source.Max.Sub(image.Pt(1, 1)) {
		test.Fatalf("bottom right mapped to %v, ok = %v; placement %v", point, ok, placement)
	}

	topOfStrip := (placement.strip.Min.Y + 1) / 2

	_, ok = placement.remote(image.Pt(right, topOfStrip), false)
	if ok {
		test.Fatal("strip accepted remote pointer input")
	}

	detail := magnify(placement, point)
	if detail.box.Empty() || detail.box.Inset(-2).Overlaps(placement.strip) {
		test.Fatalf("invalid magnifier bounds %v for strip %v", detail.box, placement.strip)
	}
}
