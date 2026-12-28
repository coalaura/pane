package main

import (
	"bytes"
	"image"
	"testing"
)

func TestWindowsMonitorCrop(test *testing.T) {
	desktop := image.Rect(0, 0, 6000, 2520)
	server := client{bounds: desktop, pixels: make([]byte, desktop.Dx()*desktop.Dy()*4)}

	crop, err := parseCrop("3440x1440+0+1080", desktop)
	if err != nil {
		test.Fatal(err)
	}

	for row := crop.Min.Y; row < crop.Max.Y; row++ {
		for column := crop.Min.X; column < crop.Max.X; column++ {
			index := 4 * (row*6000 + column)
			server.pixels[index] = byte(column)
			server.pixels[index+1] = byte(row)
			server.pixels[index+2] = byte(1 + row/256)
		}
	}

	var frame packedFrame

	frame.update(&server, crop, crop)

	if len(frame.pixels) != 3440*1440*4 {
		test.Fatal("wrong bitmap size")
	}

	for row := range 1440 {
		want := 4 * ((1080 + row) * 6000)
		dst := 4 * row * 3440

		if !bytes.Equal(frame.pixels[dst:dst+3440*4], server.pixels[want:want+3440*4]) {
			test.Fatalf("incorrect row %d", row)
		}
	}
}

func TestPackedPartialUpdatesAndSwitches(test *testing.T) {
	server := client{bounds: image.Rect(0, 0, 8, 6), pixels: make([]byte, 8*6*4)}

	for index := range 48 {
		server.pixels[4*index] = byte(index + 1)
	}

	var frame packedFrame

	check := func(src, dirty image.Rectangle, want ...byte) {
		test.Helper()

		frame.update(&server, src, dirty)

		if len(frame.pixels) != len(want)*4 {
			test.Fatal("stride")
		}

		for index, value := range want {
			if frame.pixels[4*index] != value {
				test.Fatalf("pixel %d: got %d want %d", index, frame.pixels[4*index], value)
			}
		}
	}

	crop := image.Rect(3, 2, 6, 4)
	check(crop, server.bounds, 20, 21, 22, 28, 29, 30)

	server.fill(image.Rect(4, 3, 8, 6), [4]byte{99})

	check(crop, image.Rect(4, 3, 8, 6), 20, 21, 22, 28, 99, 99)
	check(crop, image.Rect(0, 0, 1, 1), 20, 21, 22, 28, 99, 99)
	check(image.Rect(1, 1, 4, 3), image.Rectangle{}, 10, 11, 12, 18, 19, 20)
	check(image.Rect(7, 5, 8, 6), image.Rectangle{}, 99)
}
