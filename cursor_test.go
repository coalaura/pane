package main

import (
	"bufio"
	"bytes"
	"image"
	"testing"
	"time"
)

func TestCursorTransitions(t *testing.T) {
	var s cursorState

	now := time.Unix(42, 0)

	a := &cursorShape{size: image.Pt(2, 1), pixels: []byte{0, 0, 0, 255, 255, 255, 255, 255}}
	b := *a

	if !s.advance(a, now) || s.advance(&b, now) {
		t.Fatal("duplicate cursor caused a redraw")
	}

	if s.advance(&cursorShape{}, now) || s.advance(a, now.Add(50*time.Millisecond)) || s.advance(nil, now.Add(time.Second)) {
		t.Fatal("brief hide should be canceled by valid shape")
	}

	b.hot.X = 1

	if !s.advance(&b, now) || s.shape.hot.X != 1 {
		t.Fatal("hotspot change lost")
	}

	if s.advance(&cursorShape{}, now) || !s.advance(&cursorShape{}, now.Add(150*time.Millisecond)) || s.shape != nil {
		t.Fatal("sustained hide was ignored")
	}

	if !s.advance(a, now.Add(time.Second)) {
		t.Fatal("cursor failed to reappear")
	}
}

func TestCursorNegotiation(t *testing.T) {
	withCursor := []byte{2, 0, 0, 5, 0, 0, 0, 5, 0, 0, 0, 0, 255, 255, 255, 17, 255, 255, 255, 16, 255, 255, 255, 24}
	if !bytes.Equal(sessionFormat(false)[20:], withCursor) {
		t.Fatal("missing RichCursor")
	}

	if !bytes.Equal(sessionFormat(true)[20:], []byte{2, 0, 0, 2, 0, 0, 0, 5, 0, 0, 0, 0}) {
		t.Fatal("server mode must omit cursor extensions")
	}
}

func TestPositionAndXCursor(t *testing.T) {
	data := []byte{
		0, 0, 0, 2,
		0, 80, 0, 30, 0, 0, 0, 0, 255, 255, 255, 24,
		0, 1, 0, 0, 0, 3, 0, 1, 255, 255, 255, 16,
		1, 2, 3, 4, 5, 6, 0x80, 0xc0,
	}

	c := client{in: bufio.NewReader(bytes.NewReader(data))}
	dirty, err := c.update()

	if err != nil || !dirty.Empty() || c.cursor == nil || c.cursor.hot != image.Pt(1, 0) {
		t.Fatal(dirty, err, c.cursor)
	}

	if !bytes.Equal(c.cursor.pixels, []byte{3, 2, 1, 255, 6, 5, 4, 255, 6, 5, 4, 0}) {
		t.Fatal(c.cursor.pixels)
	}
}

func TestBlankCursorFallback(t *testing.T) {
	var s cursorState

	now := time.Unix(42, 0)
	if s.advance(&cursorShape{}, now) || s.advance(nil, now.Add(time.Second)) || s.shape != nil {
		t.Fatal("initial blank cursor must leave the local pointer visible")
	}
}

func TestFullUpdateKeepsCrop(t *testing.T) {
	v := viewer{c: &client{bounds: image.Rect(0, 0, 6000, 2520)}, crop: image.Rect(0, 1080, 3440, 2520)}
	if v.requestedRegion() != v.crop {
		t.Fatal("default should request crop")
	}

	v.fullUpdates = true
	if v.requestedRegion() != v.c.bounds || v.source() != v.crop {
		t.Fatal("display crop changed")
	}
}
