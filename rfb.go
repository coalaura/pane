package main

import (
	"bufio"
	"bytes"
	"crypto/des"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"math/bits"
	"net"
	"time"
)

type client struct {
	net.Conn
	serverCursor bool
	debugCursor  bool
	sawPosition  bool
	in           *bufio.Reader
	cursor       *cursorShape
	bounds       image.Rectangle
	pixels       []byte // BGRX
}

var be = binary.BigEndian

func (c *client) send(b []byte) error {
	err := c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err != nil {
		return err
	}

	_, err = c.Write(b)
	return err
}

func (c *client) read(b []byte) error {
	_, err := io.ReadFull(c.in, b)
	return err
}

func (c *client) length() (int, error) {
	var b [4]byte

	err := c.read(b[:])
	if err != nil {
		return 0, err
	}

	n := be.Uint32(b[:])
	if n > 16<<20 {
		return 0, fmt.Errorf("server message too large: %d bytes", n)
	}

	return int(n), nil
}

func (c *client) failure() error {
	n, err := c.length()
	if err != nil {
		return err
	}

	b := make([]byte, n)

	err = c.read(b)
	if err != nil {
		return err
	}

	return fmt.Errorf("server refused connection: %q", b)
}

func (c *client) handshake(password func() ([]byte, error)) error {
	c.in = bufio.NewReaderSize(c.Conn, 64<<10)

	var banner [12]byte

	err := c.read(banner[:])
	if err != nil {
		return err
	}

	minor := string(banner[8:11])
	if string(banner[:8]) != "RFB 003." || banner[11] != '\n' || (minor != "003" && minor != "007" && minor != "008") {
		return fmt.Errorf("unsupported RFB version %q", banner)
	}

	err = c.send(banner[:])
	if err != nil {
		return err
	}

	var (
		b    [24]byte
		auth uint32
	)

	if minor == "003" {
		err := c.read(b[:4])
		if err != nil {
			return err
		}

		auth = be.Uint32(b[:4])
		if auth == 0 {
			return c.failure()
		}
	} else {
		n, err := c.in.ReadByte()
		if err != nil {
			return err
		}

		if n == 0 {
			return c.failure()
		}

		types := make([]byte, n)

		err = c.read(types)
		if err != nil {
			return err
		}

		switch {
		case bytes.IndexByte(types, 2) >= 0:
			auth = 2
		case bytes.IndexByte(types, 1) >= 0:
			auth = 1
		default:
			return fmt.Errorf("unsupported authentication %v (need classic VNC or None)", types)
		}

		err = c.send([]byte{byte(auth)})
		if err != nil {
			return err
		}
	}

	switch auth {
	case 1:
	case 2:
		err := c.read(b[:16])
		if err != nil {
			return err
		}

		pass, err := password()
		if err != nil {
			return err
		}

		var key [8]byte

		copy(key[:], pass)
		clear(pass)

		for i := range key {
			key[i] = bits.Reverse8(key[i])
		}

		cipher, err := des.NewCipher(key[:])
		clear(key[:])

		if err != nil {
			return err
		}

		cipher.Encrypt(b[:8], b[:8])
		cipher.Encrypt(b[8:16], b[8:16])

		err = c.send(b[:16])
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported security type %d", auth)
	}

	if auth == 2 || minor == "008" {
		err := c.read(b[:4])
		if err != nil {
			return err
		}

		if be.Uint32(b[:4]) != 0 {
			if minor == "008" {
				return c.failure()
			}

			return fmt.Errorf("VNC authentication failed")
		}
	}

	// Share the desktop with existing viewers.
	err = c.send([]byte{1})
	if err != nil {
		return err
	}

	err = c.read(b[:])
	if err != nil {
		return err
	}

	w := int(be.Uint16(b[:2]))
	h := int(be.Uint16(b[2:4]))

	if w == 0 || h == 0 || int64(w)*int64(h) > 64<<20 {
		return fmt.Errorf("unsupported desktop size %dx%d (limit 64 Mi pixels)", w, h)
	}

	nameLength := be.Uint32(b[20:])
	if nameLength > 1<<20 {
		return fmt.Errorf("invalid desktop name length")
	}

	_, err = io.CopyN(io.Discard, c.in, int64(nameLength))
	if err != nil {
		return err
	}

	c.bounds = image.Rect(0, 0, w, h)
	c.pixels = make([]byte, 4*w*h)

	return c.send(sessionFormat(c.serverCursor))
}

func (c *client) request(r image.Rectangle, incremental bool) error {
	b := [10]byte{3}

	if incremental {
		b[1] = 1
	}

	coordinates := []int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()}

	for i, v := range coordinates {
		be.PutUint16(b[2+i*2:], uint16(v))
	}

	return c.send(b[:])
}

func (c *client) pointer(p image.Point, mask byte) error {
	b := [6]byte{5, mask}
	be.PutUint16(b[2:], uint16(p.X))
	be.PutUint16(b[4:], uint16(p.Y))

	return c.send(b[:])
}

func (c *client) key(k uint32, down bool) error {
	b := [8]byte{4}

	if down {
		b[1] = 1
	}

	be.PutUint32(b[4:], k)

	return c.send(b[:])
}

func sessionFormat(serverCursor bool) []byte {
	msg := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0}
	encodings := []int32{5, 0} // Hextile, Raw

	// Advertising cursor support disables server-side cursor rendering.
	if !serverCursor {
		encodings = append(encodings, richCursor, xCursor, pointerPos)
	}

	msg = append(msg, 2, 0, 0, byte(len(encodings)))

	for _, enc := range encodings {
		msg = be.AppendUint32(msg, uint32(enc))
	}

	return msg
}
