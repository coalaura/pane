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
	tight        bool
	wantLayout   bool
	desktop      *desktopLayout
	debugCursor  bool
	sawPosition  bool
	in           *bufio.Reader
	cursor       *cursorShape
	bounds       image.Rectangle
	pixels       []byte // BGRX
}

var be = binary.BigEndian

func (server *client) send(packet []byte) error {
	err := server.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err != nil {
		return err
	}

	_, err = server.Write(packet)
	return err
}

func (server *client) read(packet []byte) error {
	_, err := io.ReadFull(server.in, packet)
	return err
}

func (server *client) length() (int, error) {
	var packet [4]byte

	err := server.read(packet[:])
	if err != nil {
		return 0, err
	}

	length := be.Uint32(packet[:])
	if length > 16<<20 {
		return 0, fmt.Errorf("server message too large: %d bytes", length)
	}

	return int(length), nil
}

func (server *client) failure() error {
	length, err := server.length()
	if err != nil {
		return err
	}

	packet := make([]byte, length)

	err = server.read(packet)
	if err != nil {
		return err
	}

	return fmt.Errorf("server refused connection: %q", packet)
}

func (server *client) handshake(password func() ([]byte, error)) error {
	server.in = bufio.NewReaderSize(server.Conn, 64<<10)

	var banner [12]byte

	err := server.read(banner[:])
	if err != nil {
		return err
	}

	minor := string(banner[8:11])
	if string(banner[:8]) != "RFB 003." || banner[11] != '\n' || (minor != "003" && minor != "007" && minor != "008") {
		return fmt.Errorf("unsupported RFB version %q", banner)
	}

	err = server.send(banner[:])
	if err != nil {
		return err
	}

	var (
		packet [24]byte
		auth   uint32
	)

	if minor == "003" {
		err := server.read(packet[:4])
		if err != nil {
			return err
		}

		auth = be.Uint32(packet[:4])
		if auth == 0 {
			return server.failure()
		}
	} else {
		securityCount, err := server.in.ReadByte()
		if err != nil {
			return err
		}

		if securityCount == 0 {
			return server.failure()
		}

		types := make([]byte, securityCount)

		err = server.read(types)
		if err != nil {
			return err
		}

		// TightVNC skips cursor processing on full updates unless it can
		// report desktop configuration. Keep using classic authentication.
		server.tight = bytes.IndexByte(types, 16) >= 0

		switch {
		case bytes.IndexByte(types, 2) >= 0:
			auth = 2
		case bytes.IndexByte(types, 1) >= 0:
			auth = 1
		default:
			return fmt.Errorf("unsupported authentication %v (need classic VNC or None)", types)
		}

		err = server.send([]byte{byte(auth)})
		if err != nil {
			return err
		}
	}

	switch auth {
	case 1:
	case 2:
		err := server.read(packet[:16])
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

		for index := range key {
			key[index] = bits.Reverse8(key[index])
		}

		cipher, err := des.NewCipher(key[:])
		clear(key[:])

		if err != nil {
			return err
		}

		cipher.Encrypt(packet[:8], packet[:8])
		cipher.Encrypt(packet[8:16], packet[8:16])

		err = server.send(packet[:16])
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported security type %d", auth)
	}

	if auth == 2 || minor == "008" {
		err := server.read(packet[:4])
		if err != nil {
			return err
		}

		if be.Uint32(packet[:4]) != 0 {
			if minor == "008" {
				return server.failure()
			}

			return fmt.Errorf("VNC authentication failed")
		}
	}

	// Share the desktop with existing viewers.
	err = server.send([]byte{1})
	if err != nil {
		return err
	}

	err = server.read(packet[:])
	if err != nil {
		return err
	}

	width := int(be.Uint16(packet[:2]))
	height := int(be.Uint16(packet[2:4]))

	if width == 0 || height == 0 || int64(width)*int64(height) > 64<<20 {
		return fmt.Errorf("unsupported desktop size %dx%d (limit 64 Mi pixels)", width, height)
	}

	nameLength := be.Uint32(packet[20:])
	if nameLength > 1<<20 {
		return fmt.Errorf("invalid desktop name length")
	}

	_, err = io.CopyN(io.Discard, server.in, int64(nameLength))
	if err != nil {
		return err
	}

	server.bounds = image.Rect(0, 0, width, height)
	server.pixels = make([]byte, 4*width*height)

	return server.send(sessionFormat(server.serverCursor, server.wantLayout || server.tight))
}

func (server *client) request(region image.Rectangle, incremental bool) error {
	packet := [10]byte{3}

	if incremental {
		packet[1] = 1
	}

	coordinates := []int{region.Min.X, region.Min.Y, region.Dx(), region.Dy()}

	for index, value := range coordinates {
		be.PutUint16(packet[2+index*2:], uint16(value))
	}

	return server.send(packet[:])
}

func (server *client) pointer(point image.Point, mask byte) error {
	packet := [6]byte{5, mask}
	be.PutUint16(packet[2:], uint16(point.X))
	be.PutUint16(packet[4:], uint16(point.Y))

	return server.send(packet[:])
}

func (server *client) key(keysym uint32, down bool) error {
	packet := [8]byte{4}

	if down {
		packet[1] = 1
	}

	be.PutUint32(packet[4:], keysym)

	return server.send(packet[:])
}

func sessionFormat(serverCursor, wantLayout bool) []byte {
	msg := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0}
	encodings := []int32{5, 0} // Hextile, Raw

	// Advertising cursor support disables server-side cursor rendering.
	if !serverCursor {
		encodings = append(encodings, richCursor, xCursor, pointerPos)
	}

	if wantLayout {
		encodings = append(encodings, tightConfiguration, extendedDesktopSize)
	}

	msg = append(msg, 2, 0, 0, byte(len(encodings)))

	for _, enc := range encodings {
		msg = be.AppendUint32(msg, uint32(enc))
	}

	return msg
}
