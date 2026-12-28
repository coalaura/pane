package main

import "testing"

type altGrCase struct {
	base uint32
	text string
	want uint32
}

func TestAltGrText(test *testing.T) {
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

		view := viewer{server: &client{Conn: conn}, pressed: make(map[uint32]uint32)}
		view.altGr.german = true

		send := func(event keyEvent) {
			test.Helper()

			err := view.handleKey(event)
			if err != nil {
				test.Fatal(err)
			}
		}

		send(keyEvent{selector: true, down: true})
		send(keyEvent{base: tc.base, down: true, printable: true})

		err := view.committedText(tc.text)
		if err != nil {
			test.Fatal(err)
		}

		send(keyEvent{base: tc.base, printable: true})
		send(keyEvent{selector: true})

		checkKeys(test, conn, stroke{tc.want, true}, stroke{tc.want, false})
	}
}

func TestAltGrFocusAndShortcuts(test *testing.T) {
	conn := new(recordingConn)
	view := viewer{server: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

	send := func(event keyEvent) {
		test.Helper()

		err := view.handleKey(event)
		if err != nil {
			test.Fatal(err)
		}
	}

	send(keyEvent{base: 'ß', active: true, down: true, printable: true})

	err := view.release()
	if err != nil {
		test.Fatal(err)
	}

	err = view.committedText("\\")
	if err != nil {
		test.Fatal(err)
	}

	checkKeys(test, conn)

	keys := []uint32{0xffe3, 0xffe9}

	for _, key := range keys {
		send(keyEvent{base: key, down: true})
		send(keyEvent{base: 'c', printable: true, down: true})

		err = view.committedText("c")
		if err != nil {
			test.Fatal(err)
		}

		send(keyEvent{base: 'c', printable: true})
		send(keyEvent{base: key})

		checkKeys(test, conn, stroke{key, true}, stroke{'c', true}, stroke{'c', false}, stroke{key, false})
	}
}
