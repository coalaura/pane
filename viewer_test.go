package main

import (
	"bufio"
	"bytes"
	"image"
	"io"
	"net"
	"testing"
	"time"
)

type recordingConn struct {
	net.Conn
	out bytes.Buffer
}

type coordinateCase struct{ local, want image.Point }

type mouseEvent struct {
	p    image.Point
	down bool
}

type wheelCase struct {
	invert bool
	delta  int
	button byte
}

type sshCase struct{ addr, host, config string }

func (c *recordingConn) SetWriteDeadline(time.Time) error {
	return nil
}

func (c *recordingConn) Write(b []byte) (int, error) {
	return c.out.Write(b)
}

func TestContain(t *testing.T) {
	desktop := image.Rect(0, 0, 6000, 2520)

	crop, err := parseCrop("3440x1440+0+1080", desktop)
	if err != nil {
		t.Fatal(err)
	}

	invalidCrops := []string{"0x10+0+0", "1x1+6000+0", "1x1+-1+0", "3440x1440+0+1081", "3440x1440"}

	for _, s := range invalidCrops {
		_, err := parseCrop(s, desktop)
		if err == nil {
			t.Errorf("accepted %q", s)
		}
	}

	l := fit(crop, image.Pt(1920, 1080), image.Pt(1920, 1080))
	if l.dst != image.Rect(0, 138, 1920, 942) {
		t.Fatal(l.dst)
	}

	cases := []coordinateCase{
		{image.Pt(0, 138), image.Pt(0, 1080)},
		{image.Pt(1919, 941), image.Pt(3439, 2519)},
		{image.Pt(960, 540), image.Pt(1720, 1800)},
	}

	for _, tc := range cases {
		p, ok := l.remote(tc.local, false)
		if !ok || p != tc.want {
			t.Errorf("%v mapped to %v, want %v", tc.local, p, tc.want)
		}
	}

	_, ok := l.remote(image.Pt(0, 137), false)
	if ok {
		t.Error("click in letterbox")
	}

	_, ok = fit(crop, image.Point{}, image.Point{}).remote(image.Point{}, true)
	if ok {
		t.Error("empty window")
	}
}

func TestHiDPI(t *testing.T) {
	crop := image.Rect(3440, 1320, 6000, 2400)

	sizes := []image.Point{image.Pt(1000, 350), image.Pt(1377, 813), image.Pt(1600, 560)}

	for _, size := range sizes {
		l := fit(crop, image.Pt(800, 280), size)

		var (
			first image.Point
			last  image.Point
			found bool
		)

		for y := range 280 {
			for x := range 800 {
				p, ok := l.remote(image.Pt(x, y), false)
				if !ok {
					continue
				}

				if !p.In(crop) {
					t.Fatal(p)
				}

				if !found {
					first = p
					found = true
				}

				last = p
			}
		}

		if first != crop.Min || last != crop.Max.Sub(image.Pt(1, 1)) {
			t.Fatal(first, last)
		}
	}
}

func TestDragReleaseAndWheel(t *testing.T) {
	conn := new(recordingConn)
	v := viewer{c: &client{Conn: conn}}
	l := fit(image.Rect(40, 100, 140, 200), image.Pt(200, 100), image.Pt(200, 100))

	events := []mouseEvent{
		{image.Pt(10, 20), true},
		{image.Pt(50, 0), true},
		{image.Pt(350, -7), false},
	}

	for _, event := range events {
		err := v.mouse(l, event.p, 1, event.down)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := v.wheel(l, image.Pt(149, 99), -1)
	if err != nil {
		t.Fatal(err)
	}

	want := []byte{5, 1, 0, 40, 0, 100, 5, 0, 0, 139, 0, 100, 5, 8, 0, 139, 0, 199, 5, 0, 0, 139, 0, 199}
	if !bytes.Equal(conn.out.Bytes(), want) {
		t.Fatalf("pointer packets %v", conn.out.Bytes())
	}
}

func TestHextile(t *testing.T) {
	b := []byte{2, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 1, 0, 18, 0, 2, 0, 0, 0, 5,
		26, 1, 2, 3, 0, 1, 7, 8, 9, 0, 0x21, 0x10, 0}

	c := client{
		bounds: image.Rect(0, 0, 20, 4),
		pixels: make([]byte, 320),
		in:     bufio.NewReader(bytes.NewReader(b)),
	}

	r, err := c.update()
	if err != nil || r != image.Rect(1, 1, 19, 3) {
		t.Fatal(r, err)
	}

	if c.pixels[c.offset(image.Pt(3, 2))] != 7 || c.pixels[c.offset(image.Pt(18, 1))] != 1 {
		t.Fatal("bad tiles")
	}

	c.in = bufio.NewReader(bytes.NewReader([]byte{10, 0, 0, 0, 0, 1, 0xff, 0xff}))
	if c.hextile(image.Rect(0, 0, 1, 1)) == nil {
		t.Fatal("accepted out-of-bounds tile")
	}
}

func TestSession(t *testing.T) {
	local, server := net.Pipe()
	defer local.Close()
	defer server.Close()

	local.SetDeadline(time.Now().Add(3 * time.Second))
	server.SetDeadline(time.Now().Add(3 * time.Second))

	go func() {
		server.Write([]byte("RFB 003.008\n"))
		io.CopyN(io.Discard, server, 12)
		server.Write([]byte{1, 1})
		io.CopyN(io.Discard, server, 1)
		server.Write(make([]byte, 4))
		io.CopyN(io.Discard, server, 1)
		server.Write(append([]byte{0, 8, 0, 6}, make([]byte, 20)...))
		io.CopyN(io.Discard, server, 44)

		request := make([]byte, 10)

		_, err := io.ReadFull(server, request)
		if err != nil {
			return
		}

		if !bytes.Equal(request, []byte{3, 0, 0, 3, 0, 4, 0, 1, 0, 1}) {
			return
		}

		server.Write([]byte{0, 0, 0, 1, 0, 3, 0, 4, 0, 1, 0, 1, 0, 0, 0, 0, 42, 10, 5, 0})
	}()

	c := client{Conn: local}

	err := c.handshake(nil)
	if err != nil {
		t.Fatal(err)
	}

	r := image.Rect(3, 4, 4, 5)

	err = c.request(r, false)
	if err != nil {
		t.Fatal(err)
	}

	dirty, err := c.update()
	if err != nil || dirty != r || c.pixels[c.offset(r.Min)] != 42 {
		t.Fatal(dirty, err)
	}
}

func TestCursorOnlyUpdates(t *testing.T) {
	// Two rows of nine pixels, each mask row padded to two bytes.
	data := []byte{0, 0, 0, 1, 0, 7, 0, 1, 0, 9, 0, 2, 255, 255, 255, 17}
	data = append(data, bytes.Repeat([]byte{22, 33, 44, 55}, 18)...)
	data = append(data, 0x80, 0x80, 0x40, 0)
	data = append(data, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 255, 255, 255, 17)

	c := client{in: bufio.NewReader(bytes.NewReader(data))}
	r, err := c.update()

	if err != nil || !r.Empty() || c.cursor == nil || c.cursor.hot != image.Pt(7, 1) {
		t.Fatal(r, err, c.cursor)
	}

	for i := range 18 {
		alpha := byte(0)

		if i == 0 || i == 8 || i == 10 {
			alpha = 255
		}

		if !bytes.Equal(c.cursor.pixels[i*4:i*4+4], []byte{22, 33, 44, alpha}) {
			t.Errorf("pixel %d", i)
		}
	}

	_, err = c.update()
	if err != nil || c.cursor == nil || len(c.cursor.pixels) != 0 {
		t.Fatal("hidden cursor", err)
	}

	if c.readCursor(image.Pt(1, 1), image.Pt(1, 1)) == nil {
		t.Fatal("accepted invalid hotspot")
	}
}

func TestWheelDirections(t *testing.T) {
	l := fit(image.Rect(0, 0, 20, 20), image.Pt(20, 20), image.Pt(20, 20))

	cases := []wheelCase{
		{false, 1, 16},
		{false, -1, 8},
		{true, 1, 8},
		{true, -1, 16},
	}

	for _, tc := range cases {
		conn := new(recordingConn)

		v := viewer{c: &client{Conn: conn}, invertScroll: tc.invert}

		err := v.wheel(l, image.Pt(9, 8), tc.delta)
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(conn.out.Bytes(), []byte{5, tc.button, 0, 9, 0, 8, 5, 0, 0, 9, 0, 8}) {
			t.Fatal(tc, conn.out.Bytes())
		}
	}
}

func TestSSHOptions(t *testing.T) {
	cases := []sshCase{
		{"127.0.0.1:5900", "-V", ""},
		{"127.0.0.1:5900", "", "config"},
		{"missing-port", "alias", ""},
	}

	for _, test := range cases {
		conn, err := dialViewer(test.addr, test.host, test.config, "system", false)
		if err == nil {
			conn.Close()
			t.Fatal("accepted", test)
		}
	}
}
