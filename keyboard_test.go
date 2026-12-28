package main

import (
	"bytes"
	"testing"
)

type virtualKeyCase struct {
	key      uintptr
	scan     uintptr
	extended bool
	want     uint32
}

func TestWindowsKeysyms(test *testing.T) {
	cases := []virtualKeyCase{
		{0x10, 0x36, false, shiftRight},
		{0x10, 0x2a, false, shiftLeft},
		{0x11, 0, true, 0xffe4},
		{0x0d, 0, true, 0xff8d},
		{0x41, 0, false, 0},
	}

	for _, keyCase := range cases {
		got := virtualKey(keyCase.key, keyCase.scan, keyCase.extended)
		if got != keyCase.want {
			test.Errorf("virtualKey(%#x, %#x, %t) = %#x, want %#x", keyCase.key, keyCase.scan, keyCase.extended, got, keyCase.want)
		}
	}
}

func checkKeys(test *testing.T, conn *recordingConn, want ...stroke) {
	test.Helper()

	var expected bytes.Buffer

	for _, stroke := range want {
		packet := [8]byte{4}

		if stroke.down {
			packet[1] = 1
		}

		be.PutUint32(packet[4:], stroke.key)
		expected.Write(packet[:])
	}

	if !bytes.Equal(conn.out.Bytes(), expected.Bytes()) {
		test.Fatalf("RFB events %x, want %x", conn.out.Bytes(), expected.Bytes())
	}

	conn.out.Reset()
}

func TestShiftRecovery(test *testing.T) {
	conn := new(recordingConn)
	view := viewer{server: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

	send := func(keysym uint32, down bool, mods modifiers) {
		test.Helper()

		err := view.keyboard(keysym, down, mods)
		if err != nil {
			test.Fatal(err)
		}
	}

	err := view.resetShift()
	if err != nil {
		test.Fatal(err)
	}

	checkKeys(test, conn, stroke{shiftLeft, false}, stroke{shiftRight, false})
	send(shiftRight, false, modifiers{})
	checkKeys(test, conn, stroke{shiftRight, false})

	// Lost release, followed by an unmodified key.
	send(shiftLeft, true, modifiers{left: true})
	send('a', true, modifiers{})
	send('a', false, modifiers{})
	checkKeys(test, conn, stroke{shiftLeft, true}, stroke{shiftLeft, false}, stroke{'a', true}, stroke{'a', false})

	send('a', true, modifiers{right: true})
	send(shiftRight, false, modifiers{})
	send('a', false, modifiers{})
	checkKeys(test, conn, stroke{shiftRight, true}, stroke{'A', true}, stroke{shiftRight, false}, stroke{'A', false})

	send(shiftLeft, true, modifiers{left: true})

	err = view.release()
	if err != nil {
		test.Fatal(err)
	}

	checkKeys(test, conn, stroke{shiftLeft, true}, stroke{shiftLeft, false})
}

func TestCapsLock(test *testing.T) {
	conn := new(recordingConn)
	view := viewer{server: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

	keys := []uint32{capsLock, 'a'}
	states := []bool{true, false}

	for _, key := range keys {
		for _, down := range states {
			err := view.keyboard(key, down, modifiers{caps: true})
			if err != nil {
				test.Fatal(err)
			}
		}
	}

	checkKeys(test, conn, stroke{'A', true}, stroke{'A', false})

	if letterCase('a', modifiers{left: true, caps: true}) != 'a' {
		test.Error("Shift + Caps Lock should be lowercase")
	}

	if letterCase(0xff51, modifiers{caps: true}) != 0xff51 {
		test.Error("arrow key changed")
	}
}
