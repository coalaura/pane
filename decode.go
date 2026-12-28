package main

import (
	"fmt"
	"image"
	"io"
)

func (server *client) offset(point image.Point) int {
	return 4 * (point.Y*server.bounds.Dx() + point.X)
}

func (server *client) raw(rect image.Rectangle) error {
	for row := rect.Min.Y; row < rect.Max.Y; row++ {
		offset := server.offset(image.Pt(rect.Min.X, row))

		err := server.read(server.pixels[offset : offset+4*rect.Dx()])
		if err != nil {
			return err
		}
	}

	return nil
}

func (server *client) fill(rect image.Rectangle, color [4]byte) {
	for row := rect.Min.Y; row < rect.Max.Y; row++ {
		offset := server.offset(image.Pt(rect.Min.X, row))
		row := server.pixels[offset : offset+4*rect.Dx()]

		for len(row) > 0 {
			copy(row[:4], color[:])
			row = row[4:]
		}
	}
}

func (server *client) hextile(rect image.Rectangle) error {
	var (
		bg [4]byte
		fg [4]byte
	)

	for row := rect.Min.Y; row < rect.Max.Y; row += 16 {
		for column := rect.Min.X; column < rect.Max.X; column += 16 {
			tile := image.Rect(column, row, min(column+16, rect.Max.X), min(row+16, rect.Max.Y))

			flags, err := server.in.ReadByte()
			if err != nil {
				return err
			}

			if flags&1 != 0 {
				err = server.raw(tile)
				if err != nil {
					return err
				}

				continue
			}

			if flags&2 != 0 {
				err = server.read(bg[:])
				if err != nil {
					return err
				}
			}

			server.fill(tile, bg)

			if flags&4 != 0 {
				err = server.read(fg[:])
				if err != nil {
					return err
				}
			}

			if flags&8 == 0 {
				continue
			}

			count, err := server.in.ReadByte()
			if err != nil {
				return err
			}

			for subrect := 0; subrect < int(count); subrect++ {
				color := fg

				if flags&16 != 0 {
					err = server.read(color[:])
					if err != nil {
						return err
					}
				}

				var geometry [2]byte

				err = server.read(geometry[:])
				if err != nil {
					return err
				}

				pos := image.Pt(column+int(geometry[0]>>4), row+int(geometry[0]&15))

				sub := image.Rectangle{Min: pos, Max: pos.Add(image.Pt(int(geometry[1]>>4)+1, int(geometry[1]&15)+1))}
				if !sub.In(tile) {
					return fmt.Errorf("invalid hextile subrectangle %v", sub)
				}

				server.fill(sub, color)
			}
		}
	}

	return nil
}

func (server *client) update() (image.Rectangle, error) {
	var (
		dirty  image.Rectangle
		header [12]byte
	)

	for {
		kind, err := server.in.ReadByte()
		if err != nil {
			return dirty, err
		}

		switch kind {
		case 0:
			err = server.read(header[:3])
			if err != nil {
				return dirty, err
			}

			count := int(be.Uint16(header[1:3]))

			for range count {
				err = server.read(header[:])
				if err != nil {
					return dirty, err
				}

				origin := image.Pt(int(be.Uint16(header[:2])), int(be.Uint16(header[2:4])))
				size := image.Pt(int(be.Uint16(header[4:6])), int(be.Uint16(header[6:8])))

				enc := int32(be.Uint32(header[8:]))

				if enc == tightConfiguration || enc == extendedDesktopSize {
					err = server.readLayout(enc, size)
					if err != nil {
						return dirty, err
					}

					continue
				}

				// Delayed position echoes could move the local pointer backwards.
				if enc == pointerPos {
					if server.debugCursor && !server.sawPosition {
						fmt.Println("cursor: received PointerPos")
						server.sawPosition = true
					}

					continue
				}

				if enc == richCursor || enc == xCursor {
					err := server.decodeCursor(enc, origin, size)
					if err != nil {
						return dirty, err
					}

					if server.debugCursor {
						name := "RichCursor"

						if enc == xCursor {
							name = "XCursor"
						}

						fmt.Printf("cursor: %s %dx%d hotspot=%v visible=%t\n", name, size.X, size.Y, origin, len(server.cursor.pixels) != 0)
					}

					continue
				}

				rect := image.Rectangle{Min: origin, Max: origin.Add(size)}
				if rect.Empty() || !rect.In(server.bounds) {
					return dirty, fmt.Errorf("invalid server rectangle %v", rect)
				}

				switch enc {
				case 0:
					err = server.raw(rect)
				case 5:
					err = server.hextile(rect)
				default:
					return dirty, fmt.Errorf("unexpected encoding %d", enc)
				}

				if err != nil {
					return dirty, err
				}

				dirty = dirty.Union(rect)
			}

			return dirty, nil
		case 2: // Bell
		case 3: // Ignore server clipboard.
			err = server.read(header[:3])
			if err != nil {
				return dirty, err
			}

			length, err := server.length()
			if err != nil {
				return dirty, err
			}

			_, err = io.CopyN(io.Discard, server.in, int64(length))
			if err != nil {
				return dirty, err
			}
		default:
			return dirty, fmt.Errorf("unknown server message %d", kind)
		}
	}
}
