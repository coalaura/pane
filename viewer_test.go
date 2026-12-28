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
	point image.Point
	down  bool
}

type wheelCase struct {
	invert bool
	delta  int
	button byte
}

type sshCase struct{ addr, host, config string }

func (conn *recordingConn) SetWriteDeadline(time.Time) error {
	return nil
}

func (conn *recordingConn) Write(data []byte) (int, error) {
	return conn.out.Write(data)
}

func TestContain(test *testing.T) {
	desktop := image.Rect(0, 0, 6000, 2520)

	crop, err := parseCrop("3440x1440+0+1080", desktop)
	if err != nil {
		test.Fatal(err)
	}

	invalidCrops := []string{"0x10+0+0", "1x1+6000+0", "1x1+-1+0", "3440x1440+0+1081", "3440x1440"}

	for _, crop := range invalidCrops {
		_, err := parseCrop(crop, desktop)
		if err == nil {
			test.Errorf("accepted %q", crop)
		}
	}

	placement := fit(crop, image.Pt(1920, 1080), image.Pt(1920, 1080))
	if placement.dst != image.Rect(0, 138, 1920, 942) {
		test.Fatal(placement.dst)
	}

	cases := []coordinateCase{
		{image.Pt(0, 138), image.Pt(0, 1080)},
		{image.Pt(1919, 941), image.Pt(3439, 2519)},
		{image.Pt(960, 540), image.Pt(1720, 1800)},
	}

	for _, tc := range cases {
		point, ok := placement.remote(tc.local, false)
		if !ok || point != tc.want {
			test.Errorf("%v mapped to %v, want %v", tc.local, point, tc.want)
		}
	}

	_, ok := placement.remote(image.Pt(0, 137), false)
	if ok {
		test.Error("click in letterbox")
	}

	_, ok = fit(crop, image.Point{}, image.Point{}).remote(image.Point{}, true)
	if ok {
		test.Error("empty window")
	}
}

func TestHiDPI(test *testing.T) {
	crop := image.Rect(3440, 1320, 6000, 2400)

	sizes := []image.Point{image.Pt(1000, 350), image.Pt(1377, 813), image.Pt(1600, 560)}

	for _, size := range sizes {
		placement := fit(crop, image.Pt(800, 280), size)

		var (
			first image.Point
			last  image.Point
			found bool
		)

		for row := range 280 {
			for column := range 800 {
				point, ok := placement.remote(image.Pt(column, row), false)
				if !ok {
					continue
				}

				if !point.In(crop) {
					test.Fatal(point)
				}

				if !found {
					first = point
					found = true
				}

				last = point
			}
		}

		if first != crop.Min || last != crop.Max.Sub(image.Pt(1, 1)) {
			test.Fatal(first, last)
		}
	}
}

func TestDragReleaseAndWheel(test *testing.T) {
	conn := new(recordingConn)
	view := viewer{server: &client{Conn: conn}}
	placement := fit(image.Rect(40, 100, 140, 200), image.Pt(200, 100), image.Pt(200, 100))

	events := []mouseEvent{
		{image.Pt(10, 20), true},
		{image.Pt(50, 0), true},
		{image.Pt(350, -7), false},
	}

	for _, event := range events {
		err := view.mouse(placement, event.point, 1, event.down)
		if err != nil {
			test.Fatal(err)
		}
	}

	err := view.wheel(placement, image.Pt(149, 99), -1)
	if err != nil {
		test.Fatal(err)
	}

	want := []byte{5, 1, 0, 40, 0, 100, 5, 0, 0, 139, 0, 100, 5, 8, 0, 139, 0, 199, 5, 0, 0, 139, 0, 199}
	if !bytes.Equal(conn.out.Bytes(), want) {
		test.Fatalf("pointer packets %v", conn.out.Bytes())
	}
}

func TestHextile(test *testing.T) {
	data := []byte{2, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 1, 0, 18, 0, 2, 0, 0, 0, 5,
		26, 1, 2, 3, 0, 1, 7, 8, 9, 0, 0x21, 0x10, 0}

	server := client{
		bounds: image.Rect(0, 0, 20, 4),
		pixels: make([]byte, 320),
		in:     bufio.NewReader(bytes.NewReader(data)),
	}

	rect, err := server.update()
	if err != nil || rect != image.Rect(1, 1, 19, 3) {
		test.Fatal(rect, err)
	}

	if server.pixels[server.offset(image.Pt(3, 2))] != 7 || server.pixels[server.offset(image.Pt(18, 1))] != 1 {
		test.Fatal("bad tiles")
	}

	server.in = bufio.NewReader(bytes.NewReader([]byte{10, 0, 0, 0, 0, 1, 0xff, 0xff}))
	if server.hextile(image.Rect(0, 0, 1, 1)) == nil {
		test.Fatal("accepted out-of-bounds tile")
	}
}

func TestSession(test *testing.T) {
	local, peer := net.Pipe()
	defer local.Close()
	defer peer.Close()

	local.SetDeadline(time.Now().Add(3 * time.Second))
	peer.SetDeadline(time.Now().Add(3 * time.Second))

	go func() {
		peer.Write([]byte("RFB 003.008\n"))
		io.CopyN(io.Discard, peer, 12)
		peer.Write([]byte{1, 1})
		io.CopyN(io.Discard, peer, 1)
		peer.Write(make([]byte, 4))
		io.CopyN(io.Discard, peer, 1)
		peer.Write(append([]byte{0, 8, 0, 6}, make([]byte, 20)...))
		io.CopyN(io.Discard, peer, 44)

		request := make([]byte, 10)

		_, err := io.ReadFull(peer, request)
		if err != nil {
			return
		}

		if !bytes.Equal(request, []byte{3, 0, 0, 3, 0, 4, 0, 1, 0, 1}) {
			return
		}

		peer.Write([]byte{0, 0, 0, 1, 0, 3, 0, 4, 0, 1, 0, 1, 0, 0, 0, 0, 42, 10, 5, 0})
	}()

	server := client{Conn: local}

	err := server.handshake(nil)
	if err != nil {
		test.Fatal(err)
	}

	rect := image.Rect(3, 4, 4, 5)

	err = server.request(rect, false)
	if err != nil {
		test.Fatal(err)
	}

	dirty, err := server.update()
	if err != nil || dirty != rect || server.pixels[server.offset(rect.Min)] != 42 {
		test.Fatal(dirty, err)
	}
}

func TestCursorOnlyUpdates(test *testing.T) {
	// Two rows of nine pixels, each mask row padded to two bytes.
	data := []byte{0, 0, 0, 1, 0, 7, 0, 1, 0, 9, 0, 2, 255, 255, 255, 17}
	data = append(data, bytes.Repeat([]byte{22, 33, 44, 55}, 18)...)
	data = append(data, 0x80, 0x80, 0x40, 0)
	data = append(data, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 255, 255, 255, 17)

	server := client{in: bufio.NewReader(bytes.NewReader(data))}
	rect, err := server.update()

	if err != nil || !rect.Empty() || server.cursor == nil || server.cursor.hot != image.Pt(7, 1) {
		test.Fatal(rect, err, server.cursor)
	}

	for index := range 18 {
		alpha := byte(0)

		if index == 0 || index == 8 || index == 10 {
			alpha = 255
		}

		if !bytes.Equal(server.cursor.pixels[index*4:index*4+4], []byte{22, 33, 44, alpha}) {
			test.Errorf("pixel %d", index)
		}
	}

	_, err = server.update()
	if err != nil || server.cursor == nil || len(server.cursor.pixels) != 0 {
		test.Fatal("hidden cursor", err)
	}

	if server.readCursor(image.Pt(1, 1), image.Pt(1, 1)) == nil {
		test.Fatal("accepted invalid hotspot")
	}
}

func TestWheelDirections(test *testing.T) {
	placement := fit(image.Rect(0, 0, 20, 20), image.Pt(20, 20), image.Pt(20, 20))

	cases := []wheelCase{
		{false, 1, 16},
		{false, -1, 8},
		{true, 1, 8},
		{true, -1, 16},
	}

	for _, tc := range cases {
		conn := new(recordingConn)

		view := viewer{server: &client{Conn: conn}, invertScroll: tc.invert}

		err := view.wheel(placement, image.Pt(9, 8), tc.delta)
		if err != nil {
			test.Fatal(err)
		}

		if !bytes.Equal(conn.out.Bytes(), []byte{5, tc.button, 0, 9, 0, 8, 5, 0, 0, 9, 0, 8}) {
			test.Fatal(tc, conn.out.Bytes())
		}
	}
}

func TestSSHOptions(test *testing.T) {
	cases := []sshCase{
		{"127.0.0.1:5900", "-V", ""},
		{"127.0.0.1:5900", "", "config"},
		{"missing-port", "alias", ""},
	}

	for _, sshCase := range cases {
		conn, err := dialViewer(sshCase.addr, sshCase.host, sshCase.config, "system", false)
		if err == nil {
			conn.Close()
			test.Fatal("accepted", sshCase)
		}
	}
}
