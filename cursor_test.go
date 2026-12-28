package main

import (
	"bufio"
	"bytes"
	"image"
	"testing"
	"time"
)

func TestCursorTransitions(test *testing.T) {
	var state cursorState

	now := time.Unix(42, 0)

	visible := &cursorShape{size: image.Pt(2, 1), pixels: []byte{0, 0, 0, 255, 255, 255, 255, 255}}
	alternate := *visible

	if !state.advance(visible, now) || state.advance(&alternate, now) {
		test.Fatal("duplicate cursor caused a redraw")
	}

	if state.advance(&cursorShape{}, now) || state.advance(visible, now.Add(50*time.Millisecond)) || state.advance(nil, now.Add(time.Second)) {
		test.Fatal("brief hide should be canceled by valid shape")
	}

	alternate.hot.X = 1

	if !state.advance(&alternate, now) || state.shape.hot.X != 1 {
		test.Fatal("hotspot change lost")
	}

	if state.advance(&cursorShape{}, now) || !state.advance(&cursorShape{}, now.Add(150*time.Millisecond)) || state.shape != nil {
		test.Fatal("sustained hide was ignored")
	}

	if !state.advance(visible, now.Add(time.Second)) {
		test.Fatal("cursor failed to reappear")
	}
}

func TestCursorNegotiation(test *testing.T) {
	withCursor := []byte{2, 0, 0, 5, 0, 0, 0, 5, 0, 0, 0, 0, 255, 255, 255, 17, 255, 255, 255, 16, 255, 255, 255, 24}
	if !bytes.Equal(sessionFormat(false, false)[20:], withCursor) {
		test.Fatal("missing RichCursor")
	}

	if !bytes.Equal(sessionFormat(true, false)[20:], []byte{2, 0, 0, 2, 0, 0, 0, 5, 0, 0, 0, 0}) {
		test.Fatal("server mode must omit cursor extensions")
	}
}

func TestPositionAndXCursor(test *testing.T) {
	data := []byte{
		0, 0, 0, 2,
		0, 80, 0, 30, 0, 0, 0, 0, 255, 255, 255, 24,
		0, 1, 0, 0, 0, 3, 0, 1, 255, 255, 255, 16,
		1, 2, 3, 4, 5, 6, 0x80, 0xc0,
	}

	server := client{in: bufio.NewReader(bytes.NewReader(data))}
	dirty, err := server.update()

	if err != nil || !dirty.Empty() || server.cursor == nil || server.cursor.hot != image.Pt(1, 0) {
		test.Fatal(dirty, err, server.cursor)
	}

	if !bytes.Equal(server.cursor.pixels, []byte{3, 2, 1, 255, 6, 5, 4, 255, 6, 5, 4, 0}) {
		test.Fatal(server.cursor.pixels)
	}
}

func TestBlankCursorFallback(test *testing.T) {
	var state cursorState

	now := time.Unix(42, 0)
	if state.advance(&cursorShape{}, now) || state.advance(nil, now.Add(time.Second)) || state.shape != nil {
		test.Fatal("initial blank cursor must leave the local pointer visible")
	}
}

func TestFullUpdateKeepsCrop(test *testing.T) {
	view := viewer{server: &client{bounds: image.Rect(0, 0, 6000, 2520)}, crop: image.Rect(0, 1080, 3440, 2520)}
	if view.requestedRegion() != view.crop {
		test.Fatal("default should request crop")
	}

	view.fullUpdates = true
	if view.requestedRegion() != view.server.bounds || view.source() != view.crop {
		test.Fatal("display crop changed")
	}
}
