package main

import (
	"bufio"
	"bytes"
	"image"
	"testing"
	"time"
)

type cursorConn struct {
	recordingConn
	input *bytes.Reader
}

func (conn *cursorConn) Read(packet []byte) (int, error) {
	return conn.input.Read(packet)
}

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

func TestTightCursorNegotiation(test *testing.T) {
	// TightVNC offers classic authentication alongside its extensions.
	banner := "RFB 003.008\n"
	input := append([]byte(banner), 2, 1, 16, 0, 0, 0, 0)
	input = append(input, 0, 8, 0, 6)
	input = append(input, make([]byte, 20)...)
	modes := []bool{false, true}

	for _, serverCursor := range modes {
		conn := &cursorConn{input: bytes.NewReader(input)}
		server := client{Conn: conn, serverCursor: serverCursor}

		err := server.handshake(nil)
		if err != nil {
			test.Fatal(err)
		}

		want := append([]byte(banner), 1, 1)
		want = append(want, sessionFormat(serverCursor, true)...)

		if !server.tight || !bytes.Equal(conn.out.Bytes(), want) {
			test.Fatalf("unexpected TightVNC handshake for server cursor=%t: %x", serverCursor, conn.out.Bytes())
		}
	}
}

func TestCursorModes(test *testing.T) {
	arrow := &cursorShape{size: image.Pt(1, 1), pixels: []byte{0, 0, 0, 255}}
	resize := &cursorShape{size: image.Pt(1, 1), pixels: []byte{255, 255, 255, 255}}
	modes := []bool{false, true}

	for _, local := range modes {
		view := viewer{server: new(client), localCursor: local}
		if !view.advanceCursor(arrow) || !view.advanceCursor(resize) || view.state.shape != resize {
			test.Fatalf("cursor change lost with local=%t", local)
		}
	}

	view := viewer{server: &client{serverCursor: true}}
	if !view.advanceCursor(nil) || view.advanceCursor(nil) {
		test.Fatal("expected a persistent server cursor marker")
	}

	marker := view.state.shape
	offset := 4 * (marker.hot.Y*marker.size.X + marker.hot.X)

	if marker.pixels[offset+3] != 255 {
		test.Fatal("invisible hotspot")
	}
}

func TestTightCursorRefresh(test *testing.T) {
	conn := new(recordingConn)
	view := viewer{server: &client{Conn: conn, tight: true}}
	size := image.Pt(80, 60)
	placement := fit(image.Rect(100, 200, 180, 260), size, size)

	err := view.mouse(placement, image.Pt(1, 2), 1, true)
	if err != nil {
		test.Fatal(err)
	}

	due := view.cursorDue

	err = view.mouse(placement, image.Pt(3, 4), 0, false)
	if err != nil || due.IsZero() || view.cursorDue != due {
		test.Fatal("drag did not coalesce cursor requests", err)
	}

	conn.out.Reset()

	err = view.refreshCursor(due.Add(-time.Millisecond))
	if err != nil || conn.out.Len() != 0 {
		test.Fatal("premature cursor refresh", err)
	}

	err = view.refreshCursor(due)
	if err != nil || !view.cursorDue.IsZero() || !bytes.Equal(conn.out.Bytes(), []byte{3, 0, 0, 103, 0, 204, 0, 1, 0, 1}) {
		test.Fatal("expected one pixel at the latest pointer position", conn.out.Bytes(), err)
	}

	err = view.mouse(placement, image.Pt(3, 4), 1, false)
	if err != nil {
		test.Fatal(err)
	}

	view.advanceCursor(&cursorShape{size: image.Pt(1, 1), pixels: []byte{0, 0, 0, 255}})

	if !view.cursorDue.IsZero() {
		test.Fatal("a normal cursor update should cancel the pending refresh")
	}
}

func TestTightHiddenCursor(test *testing.T) {
	conn := new(recordingConn)
	view := viewer{server: &client{Conn: conn, tight: true}}
	size := image.Pt(80, 60)
	placement := fit(image.Rectangle{Max: size}, size, size)

	move := func(position int) {
		test.Helper()

		err := view.mouse(placement, image.Pt(position, 1), 0, false)
		if err != nil {
			test.Fatal(err)
		}
	}

	move(1)
	view.advanceCursor(&cursorShape{})

	if !view.cursorDue.IsZero() {
		test.Fatal("empty shape did not cancel pending refresh")
	}

	view.advanceCursor(nil)
	move(2)

	if !view.cursorDue.IsZero() || conn.out.Len() != 12 {
		test.Fatal("expected only pointer events while the server cursor is hidden")
	}

	resize := &cursorShape{size: image.Pt(1, 1), pixels: []byte{255, 255, 255, 255}}
	if !view.advanceCursor(resize) || view.state.shape != resize {
		test.Fatal("visible cursor did not replace the default pointer")
	}

	move(3)

	if view.cursorDue.IsZero() {
		test.Fatal("visible shape did not restore cursor refreshes")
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
