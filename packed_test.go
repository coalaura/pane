package main

import (
	"bytes"
	"image"
	"testing"
)

func TestWindowsMonitorCrop(t *testing.T) {
	desktop := image.Rect(0, 0, 6000, 2520)
	c := client{bounds: desktop, pixels: make([]byte, desktop.Dx()*desktop.Dy()*4)}

	crop, err := parseCrop("3440x1440+0+1080", desktop)
	if err != nil {
		t.Fatal(err)
	}

	for y := crop.Min.Y; y < crop.Max.Y; y++ {
		for x := crop.Min.X; x < crop.Max.X; x++ {
			i := 4 * (y*6000 + x)
			c.pixels[i] = byte(x)
			c.pixels[i+1] = byte(y)
			c.pixels[i+2] = byte(1 + y/256)
		}
	}

	var f packedFrame

	f.update(&c, crop, crop)

	if len(f.pixels) != 3440*1440*4 {
		t.Fatal("wrong bitmap size")
	}

	for row := range 1440 {
		want := 4 * ((1080 + row) * 6000)
		dst := 4 * row * 3440

		if !bytes.Equal(f.pixels[dst:dst+3440*4], c.pixels[want:want+3440*4]) {
			t.Fatalf("incorrect row %d", row)
		}
	}
}

func TestPackedPartialUpdatesAndSwitches(t *testing.T) {
	c := client{bounds: image.Rect(0, 0, 8, 6), pixels: make([]byte, 8*6*4)}

	for i := range 48 {
		c.pixels[4*i] = byte(i + 1)
	}

	var f packedFrame

	check := func(src, dirty image.Rectangle, want ...byte) {
		t.Helper()

		f.update(&c, src, dirty)

		if len(f.pixels) != len(want)*4 {
			t.Fatal("stride")
		}

		for i, b := range want {
			if f.pixels[4*i] != b {
				t.Fatalf("pixel %d: got %d want %d", i, f.pixels[4*i], b)
			}
		}
	}

	crop := image.Rect(3, 2, 6, 4)
	check(crop, c.bounds, 20, 21, 22, 28, 29, 30)

	c.fill(image.Rect(4, 3, 8, 6), [4]byte{99})

	check(crop, image.Rect(4, 3, 8, 6), 20, 21, 22, 28, 99, 99)
	check(crop, image.Rect(0, 0, 1, 1), 20, 21, 22, 28, 99, 99)
	check(image.Rect(1, 1, 4, 3), image.Rectangle{}, 10, 11, 12, 18, 19, 20)
	check(image.Rect(7, 5, 8, 6), image.Rectangle{}, 99)
}
