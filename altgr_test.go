package main

import "testing"

type altGrCase struct {
	base uint32
	text string
	want uint32
}

func TestAltGrText(t *testing.T) {
	cases := []altGrCase{
		{'ß', "\\", '\\'},
		{'ß', "", '\\'},
		{'q', "@", '@'},
		{'e', "€", 0x20ac},
		{'7', "{", '{'},
		{'8', "[", '['},
		{'9', "]", ']'},
		{'0', "}", '}'},
		{'<', "|", '|'},
		{'q', "", '@'},
		{'q', "Ω", 0x010003a9},
	}

	for _, tc := range cases {
		conn := new(recordingConn)

		v := viewer{c: &client{Conn: conn}, pressed: make(map[uint32]uint32)}
		v.altGr.german = true

		send := func(e keyEvent) {
			t.Helper()

			err := v.handleKey(e)
			if err != nil {
				t.Fatal(err)
			}
		}

		send(keyEvent{selector: true, down: true})
		send(keyEvent{base: tc.base, down: true, printable: true})

		err := v.committedText(tc.text)
		if err != nil {
			t.Fatal(err)
		}

		send(keyEvent{base: tc.base, printable: true})
		send(keyEvent{selector: true})

		checkKeys(t, conn, stroke{tc.want, true}, stroke{tc.want, false})
	}
}

func TestAltGrFocusAndShortcuts(t *testing.T) {
	conn := new(recordingConn)
	v := viewer{c: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

	send := func(e keyEvent) {
		t.Helper()

		err := v.handleKey(e)
		if err != nil {
			t.Fatal(err)
		}
	}

	send(keyEvent{base: 'ß', active: true, down: true, printable: true})

	err := v.release()
	if err != nil {
		t.Fatal(err)
	}

	err = v.committedText("\\")
	if err != nil {
		t.Fatal(err)
	}

	checkKeys(t, conn)

	keys := []uint32{0xffe3, 0xffe9}

	for _, key := range keys {
		send(keyEvent{base: key, down: true})
		send(keyEvent{base: 'c', printable: true, down: true})

		err = v.committedText("c")
		if err != nil {
			t.Fatal(err)
		}

		send(keyEvent{base: 'c', printable: true})
		send(keyEvent{base: key})

		checkKeys(t, conn, stroke{key, true}, stroke{'c', true}, stroke{'c', false}, stroke{key, false})
	}
}
