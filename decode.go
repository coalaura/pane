package main

import (
	"fmt"
	"image"
	"io"
)

func (c *client) offset(p image.Point) int {
	return 4 * (p.Y*c.bounds.Dx() + p.X)
}

func (c *client) raw(r image.Rectangle) error {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := c.offset(image.Pt(r.Min.X, y))

		err := c.read(c.pixels[i : i+4*r.Dx()])
		if err != nil {
			return err
		}
	}

	return nil
}

func (c *client) fill(r image.Rectangle, color [4]byte) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := c.offset(image.Pt(r.Min.X, y))
		row := c.pixels[i : i+4*r.Dx()]

		for len(row) > 0 {
			copy(row[:4], color[:])
			row = row[4:]
		}
	}
}

func (c *client) hextile(r image.Rectangle) error {
	var (
		bg [4]byte
		fg [4]byte
	)

	for y := r.Min.Y; y < r.Max.Y; y += 16 {
		for x := r.Min.X; x < r.Max.X; x += 16 {
			tile := image.Rect(x, y, min(x+16, r.Max.X), min(y+16, r.Max.Y))

			flags, err := c.in.ReadByte()
			if err != nil {
				return err
			}

			if flags&1 != 0 {
				err = c.raw(tile)
				if err != nil {
					return err
				}

				continue
			}

			if flags&2 != 0 {
				err = c.read(bg[:])
				if err != nil {
					return err
				}
			}

			c.fill(tile, bg)

			if flags&4 != 0 {
				err = c.read(fg[:])
				if err != nil {
					return err
				}
			}

			if flags&8 == 0 {
				continue
			}

			count, err := c.in.ReadByte()
			if err != nil {
				return err
			}

			for i := 0; i < int(count); i++ {
				color := fg

				if flags&16 != 0 {
					err = c.read(color[:])
					if err != nil {
						return err
					}
				}

				var b [2]byte

				err = c.read(b[:])
				if err != nil {
					return err
				}

				pos := image.Pt(x+int(b[0]>>4), y+int(b[0]&15))

				sub := image.Rectangle{Min: pos, Max: pos.Add(image.Pt(int(b[1]>>4)+1, int(b[1]&15)+1))}
				if !sub.In(tile) {
					return fmt.Errorf("invalid hextile subrectangle %v", sub)
				}

				c.fill(sub, color)
			}
		}
	}

	return nil
}

func (c *client) update() (image.Rectangle, error) {
	var (
		dirty image.Rectangle
		b     [12]byte
	)

	for {
		kind, err := c.in.ReadByte()
		if err != nil {
			return dirty, err
		}

		switch kind {
		case 0:
			err = c.read(b[:3])
			if err != nil {
				return dirty, err
			}

			count := int(be.Uint16(b[1:3]))

			for range count {
				err = c.read(b[:])
				if err != nil {
					return dirty, err
				}

				p := image.Pt(int(be.Uint16(b[:2])), int(be.Uint16(b[2:4])))
				size := image.Pt(int(be.Uint16(b[4:6])), int(be.Uint16(b[6:8])))

				enc := int32(be.Uint32(b[8:]))

				// Delayed position echoes could move the local pointer backwards.
				if enc == pointerPos {
					if c.debugCursor && !c.sawPosition {
						fmt.Println("cursor: received PointerPos")
						c.sawPosition = true
					}

					continue
				}

				if enc == richCursor || enc == xCursor {
					err := c.decodeCursor(enc, p, size)
					if err != nil {
						return dirty, err
					}

					if c.debugCursor {
						name := "RichCursor"

						if enc == xCursor {
							name = "XCursor"
						}

						fmt.Printf("cursor: %s %dx%d hotspot=%v visible=%t\n", name, size.X, size.Y, p, len(c.cursor.pixels) != 0)
					}

					continue
				}

				r := image.Rectangle{Min: p, Max: p.Add(size)}
				if r.Empty() || !r.In(c.bounds) {
					return dirty, fmt.Errorf("invalid server rectangle %v", r)
				}

				switch enc {
				case 0:
					err = c.raw(r)
				case 5:
					err = c.hextile(r)
				default:
					return dirty, fmt.Errorf("unexpected encoding %d", enc)
				}

				if err != nil {
					return dirty, err
				}

				dirty = dirty.Union(r)
			}

			return dirty, nil
		case 2: // Bell
		case 3: // Ignore server clipboard.
			err = c.read(b[:3])
			if err != nil {
				return dirty, err
			}

			n, err := c.length()
			if err != nil {
				return dirty, err
			}

			_, err = io.CopyN(io.Discard, c.in, int64(n))
			if err != nil {
				return dirty, err
			}
		default:
			return dirty, fmt.Errorf("unknown server message %d", kind)
		}
	}
}
