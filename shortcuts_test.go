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

func TestShortcutStripAtHighDPI(test *testing.T) {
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

	// At 2x DPI the last logical pixel of the strip must not reach the remote.
	placement := fitDesktop(source, output.Div(2), output, height)
	bottom := (placement.dst.Max.Y - 1) / 2
	right := (placement.dst.Max.X - 1) / 2

	point, ok := placement.remote(image.Pt(right, bottom), false)
	if !ok || point != source.Max.Sub(image.Pt(1, 1)) {
		test.Fatalf("bottom right mapped to %v, ok = %v; placement %v", point, ok, placement)
	}

	lastStripRow := height/2 - 1

	_, ok = placement.remote(image.Pt(right, lastStripRow), false)
	if ok {
		test.Fatal("strip accepted remote pointer input")
	}

	detail := magnify(placement, source.Min)
	if detail.box.Empty() || detail.box.Inset(-2).Overlaps(placement.strip) {
		test.Fatalf("invalid magnifier bounds %v for strip %v", detail.box, placement.strip)
	}
}

func TestShortcutStripTopEdge(test *testing.T) {
	var strip shortcutStrip

	err := strip.initFont()
	if err != nil {
		test.Fatal(err)
	}

	src := image.Rect(0, 1080, 3440, 2520)
	window := image.Pt(860, 384)

	percentages := []int{100, 125, 150, 175, 200}

	for _, percent := range percentages {
		output := window.Mul(percent).Div(100)
		textSize := scaleEdge(shortcutTextSize, window.Y, output.Y)

		height := strip.height(output.X, textSize)
		placement := fitDesktop(src, window, output, height)

		if height != 24*percent/100 || placement.strip != image.Rect(0, 0, output.X, height) || placement.dst != image.Rect(0, height, output.X, output.Y) {
			test.Fatalf("unexpected layout at %d%%: %+v", percent, placement)
		}

		var pick selection

		if pick.begin(placement, image.Pt(0, 23)) {
			test.Fatal("shortcut strip started a crop")
		}

		if !pick.begin(placement, image.Pt(0, 24)) || pick.anchor != src.Min {
			test.Fatalf("first desktop pixel mapped to %v", pick.anchor)
		}

		pick.finish(placement, window.Sub(image.Pt(1, 1)))

		if pick.rect() != src {
			test.Fatalf("got %v, want %v", pick.rect(), src)
		}
	}
}
