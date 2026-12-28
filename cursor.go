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

func (c *client) readCursor(hot, size image.Point) error {
	return c.decodeCursor(richCursor, hot, size)
}

func (c *client) decodeCursor(encoding int32, hot, size image.Point) error {
	if size.X == 0 || size.Y == 0 {
		c.cursor = &cursorShape{}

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

		err := c.read(colors[:])
		if err != nil {
			return err
		}

		bitmap := make([]byte, stride*size.Y)

		err = c.read(bitmap)
		if err != nil {
			return err
		}

		for y := 0; y < size.Y; y++ {
			for x := 0; x < size.X; x++ {
				offset := 3

				if bitmap[y*stride+x/8]&(0x80>>(x%8)) != 0 {
					offset = 0
				}

				i := 4 * (y*size.X + x)

				pixels[i] = colors[offset+2]
				pixels[i+1] = colors[offset+1]
				pixels[i+2] = colors[offset]
			}
		}
	} else {
		err := c.read(pixels)
		if err != nil {
			return err
		}
	}

	mask := make([]byte, stride*size.Y)

	err := c.read(mask)
	if err != nil {
		return err
	}

	var visible bool

	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			alpha := byte(0)

			if mask[y*stride+x/8]&(0x80>>(x%8)) != 0 {
				visible = true
				alpha = 255
			}

			pixels[4*(y*size.X+x)+3] = alpha
		}
	}

	if !visible {
		c.cursor = &cursorShape{}

		return nil
	}

	c.cursor = &cursorShape{size: size, hot: hot, pixels: pixels}

	return nil
}

func (s *cursorState) advance(next *cursorShape, now time.Time) bool {
	if next != nil {
		if len(next.pixels) == 0 {
			if s.hideAt.IsZero() && s.shape != nil {
				s.hideAt = now.Add(120 * time.Millisecond)
			}
		} else {
			s.hideAt = time.Time{}
			if s.shape != nil && s.shape.size == next.size && s.shape.hot == next.hot && bytes.Equal(s.shape.pixels, next.pixels) {
				return false
			}

			s.shape = next

			return true
		}
	}

	if !s.hideAt.IsZero() && !now.Before(s.hideAt) {
		s.hideAt = time.Time{}
		s.shape = nil

		return true
	}

	return false
}
