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

func TestWindowsKeysyms(t *testing.T) {
	cases := []virtualKeyCase{
		{0x10, 0x36, false, shiftRight},
		{0x10, 0x2a, false, shiftLeft},
		{0x11, 0, true, 0xffe4},
		{0x0d, 0, true, 0xff8d},
		{0x41, 0, false, 0},
	}

	for _, test := range cases {
		got := virtualKey(test.key, test.scan, test.extended)
		if got != test.want {
			t.Errorf("virtualKey(%#x, %#x, %t) = %#x, want %#x", test.key, test.scan, test.extended, got, test.want)
		}
	}
}

func checkKeys(t *testing.T, conn *recordingConn, want ...stroke) {
	t.Helper()

	var expected bytes.Buffer

	for _, s := range want {
		b := [8]byte{4}

		if s.down {
			b[1] = 1
		}

		be.PutUint32(b[4:], s.key)
		expected.Write(b[:])
	}

	if !bytes.Equal(conn.out.Bytes(), expected.Bytes()) {
		t.Fatalf("RFB events %x, want %x", conn.out.Bytes(), expected.Bytes())
	}

	conn.out.Reset()
}

func TestShiftRecovery(t *testing.T) {
	conn := new(recordingConn)
	v := viewer{c: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

	send := func(k uint32, down bool, m modifiers) {
		t.Helper()

		err := v.keyboard(k, down, m)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := v.resetShift()
	if err != nil {
		t.Fatal(err)
	}

	checkKeys(t, conn, stroke{shiftLeft, false}, stroke{shiftRight, false})
	send(shiftRight, false, modifiers{})
	checkKeys(t, conn, stroke{shiftRight, false})

	// Lost release, followed by an unmodified key.
	send(shiftLeft, true, modifiers{left: true})
	send('a', true, modifiers{})
	send('a', false, modifiers{})
	checkKeys(t, conn, stroke{shiftLeft, true}, stroke{shiftLeft, false}, stroke{'a', true}, stroke{'a', false})

	send('a', true, modifiers{right: true})
	send(shiftRight, false, modifiers{})
	send('a', false, modifiers{})
	checkKeys(t, conn, stroke{shiftRight, true}, stroke{'A', true}, stroke{shiftRight, false}, stroke{'A', false})

	send(shiftLeft, true, modifiers{left: true})

	err = v.release()
	if err != nil {
		t.Fatal(err)
	}

	checkKeys(t, conn, stroke{shiftLeft, true}, stroke{shiftLeft, false})
}

func TestCapsLock(t *testing.T) {
	conn := new(recordingConn)
	v := viewer{c: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

	keys := []uint32{capsLock, 'a'}
	states := []bool{true, false}

	for _, key := range keys {
		for _, down := range states {
			err := v.keyboard(key, down, modifiers{caps: true})
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	checkKeys(t, conn, stroke{'A', true}, stroke{'A', false})

	if letterCase('a', modifiers{left: true, caps: true}) != 'a' {
		t.Error("Shift + Caps Lock should be lowercase")
	}

	if letterCase(0xff51, modifiers{caps: true}) != 0xff51 {
		t.Error("arrow key changed")
	}
}
