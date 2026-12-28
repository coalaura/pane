package main

import (
	"bufio"
	"bytes"
	"errors"
	"image"
	"io"
	"net"
	"slices"
	"testing"
	"time"
)

func layoutMessage(enc int32) []byte {
	data := []byte{0, 0, 0, 1, 0, 0, 0, 0, 0x17, 0x70, 9, 0xd8}
	data = be.AppendUint32(data, uint32(enc))
	data = append(data, 4, 0, 0, 0)

	screens := [][4]uint16{{0, 1080, 3440, 1440}, {432, 0, 2560, 1080}, {3440, 1320, 2560, 1080}, {5999, 2520, 100, 100}}

	for index, coords := range screens {
		if enc == extendedDesktopSize {
			data = be.AppendUint32(data, uint32(index+1))
		}

		for _, value := range coords {
			data = be.AppendUint16(data, value)
		}

		if enc == extendedDesktopSize {
			data = be.AppendUint32(data, 0)
		}
	}

	return data
}

func TestMonitorReports(test *testing.T) {
	encodings := []int32{tightConfiguration, extendedDesktopSize}

	for _, enc := range encodings {
		data := layoutMessage(enc)

		server := client{bounds: image.Rect(0, 0, 6000, 2520), in: bufio.NewReader(bytes.NewReader(data))}
		dirty, err := server.update()

		if err != nil || !dirty.Empty() || server.desktop == nil || !slices.Equal(server.desktop.Monitors, []string{"3440x1440+0+1080", "2560x1080+432+0", "2560x1080+3440+1320"}) {
			test.Fatalf("%d: %+v %v", enc, server.desktop, err)
		}

		server.in.Reset(bytes.NewReader(data[:len(data)-1]))

		_, err = server.update()
		if err == nil {
			test.Error("accepted truncated layout")
		}
	}
}

func TestDetectDisplays(test *testing.T) {
	cases := []bool{false, true}

	for _, metadata := range cases {
		local, peer := net.Pipe()
		server := client{Conn: local, in: bufio.NewReader(local), bounds: image.Rect(0, 0, 6000, 2520), pixels: make([]byte, 4)}

		go func() {
			defer peer.Close()
			peer.SetDeadline(time.Now().Add(2 * time.Second))

			var request [10]byte

			_, err := io.ReadFull(peer, request[:])
			if err != nil || request != [10]byte{3, 0, 0, 0, 0, 0, 0, 1, 0, 1} {
				return
			}

			if metadata {
				peer.Write(layoutMessage(tightConfiguration))
			} else {
				peer.Write([]byte{0, 0, 0, 1, 0, 0, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0})
			}
		}()

		desktop, err := server.detect()
		local.Close()

		if err != nil || desktop.bounds() != server.bounds || metadata != (len(desktop.screens()) == 3) {
			test.Fatalf("metadata=%v: %v %v", metadata, desktop, err)
		}
	}
}

func TestCropMapEdges(test *testing.T) {
	mapping := projection{image.Rect(0, 0, 6000, 2520), image.Rect(17, 9, 364, 155)}
	crop := image.Rect(0, 1080, 3440, 2520)

	drag := cropMap{original: crop, start: mapping.rect(crop).Min, corner: 0}

	got := drag.drag(mapping, image.Pt(-100, -100))
	if got != image.Rect(0, 0, 3440, 2520) {
		test.Fatal(got)
	}

	drag.corner = -1

	got = drag.drag(mapping, image.Pt(1000, 1000))
	if got != image.Rect(2560, 1080, 6000, 2520) {
		test.Fatal(got)
	}

	drag.original = image.Rectangle{}
	drag.start = mapping.canvas.Max

	got = drag.drag(mapping, mapping.canvas.Min)
	if got != mapping.desktop {
		test.Fatal(got)
	}
}

func TestLaunchEvents(test *testing.T) {
	launcher := newLauncher(test.TempDir())
	launcher.busy = true
	launcher.events <- sessionEvent{done: true, err: errors.New("connection failed")}
	launcher.receive()

	if launcher.busy || launcher.connected || !launcher.failure {
		test.Fatal("failure must return to the launcher")
	}

	launcher.busy = true
	launcher.probing = true
	launcher.events <- sessionEvent{done: true, desktop: desktopFor(image.Pt(6000, 2520))}
	launcher.receive()

	if launcher.busy || launcher.connected || launcher.probing || launcher.desktop().Width != 6000 {
		test.Fatal("detection should keep the launcher open")
	}

	launcher.events <- sessionEvent{connected: true}
	launcher.receive()

	if !launcher.connected {
		test.Fatal("viewer ready should close the launcher")
	}
}
