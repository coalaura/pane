package main

import (
	"bytes"
	"fmt"
	"image"
	"time"
)

const (
	richCursor = -239
	xCursor    = -240
	pointerPos = -232
)

// A zero-sized RFB cursor hides the pointer.
type cursorShape struct {
	size, hot image.Point
	pixels    []byte // BGRA
}

// Some servers briefly send a blank cursor between shapes.
type cursorState struct {
	shape  *cursorShape
	hideAt time.Time
}

func (server *client) readCursor(hot, size image.Point) error {
	return server.decodeCursor(richCursor, hot, size)
}

func (server *client) decodeCursor(encoding int32, hot, size image.Point) error {
	if size.X == 0 || size.Y == 0 {
		server.cursor = &cursorShape{}

		return nil
	}

	if size.X > 1024 || size.Y > 1024 || !hot.In(image.Rectangle{Max: size}) {
		return fmt.Errorf("invalid cursor size %v or hotspot %v", size, hot)
	}

	pixels := make([]byte, 4*size.X*size.Y)
	stride := (size.X + 7) / 8

	if encoding == xCursor {
		// XCursor has two RGB colors followed by color and visibility planes.
		var colors [6]byte

		err := server.read(colors[:])
		if err != nil {
			return err
		}

		bitmap := make([]byte, stride*size.Y)

		err = server.read(bitmap)
		if err != nil {
			return err
		}

		for row := 0; row < size.Y; row++ {
			for column := 0; column < size.X; column++ {
				colorOffset := 3

				if bitmap[row*stride+column/8]&(0x80>>(column%8)) != 0 {
					colorOffset = 0
				}

				offset := 4 * (row*size.X + column)

				pixels[offset] = colors[colorOffset+2]
				pixels[offset+1] = colors[colorOffset+1]
				pixels[offset+2] = colors[colorOffset]
			}
		}
	} else {
		err := server.read(pixels)
		if err != nil {
			return err
		}
	}

	mask := make([]byte, stride*size.Y)

	err := server.read(mask)
	if err != nil {
		return err
	}

	var visible bool

	for row := 0; row < size.Y; row++ {
		for column := 0; column < size.X; column++ {
			alpha := byte(0)

			if mask[row*stride+column/8]&(0x80>>(column%8)) != 0 {
				visible = true
				alpha = 255
			}

			pixels[4*(row*size.X+column)+3] = alpha
		}
	}

	if !visible {
		server.cursor = &cursorShape{}

		return nil
	}

	server.cursor = &cursorShape{size: size, hot: hot, pixels: pixels}

	return nil
}

func (state *cursorState) advance(next *cursorShape, now time.Time) bool {
	if next != nil {
		if len(next.pixels) == 0 {
			if state.hideAt.IsZero() && state.shape != nil {
				state.hideAt = now.Add(120 * time.Millisecond)
			}
		} else {
			state.hideAt = time.Time{}
			if state.shape != nil && state.shape.size == next.size && state.shape.hot == next.hot && bytes.Equal(state.shape.pixels, next.pixels) {
				return false
			}

			state.shape = next

			return true
		}
	}

	if !state.hideAt.IsZero() && !now.Before(state.hideAt) {
		state.hideAt = time.Time{}
		state.shape = nil

		return true
	}

	return false
}
