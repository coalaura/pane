package main

import "testing"

type altGrCase struct {
	base uint32
	text string
	want uint32
}

func TestLayoutText(test *testing.T) {
	cases := []altGrCase{
		{0xb4, "`", '`'},
		{'1', "!", '!'},
		{'1', "&", '&'},
		{'a', "A", 'A'},
		{'a', "\u03a9", 0x010003a9},
	}

	for _, entry := range cases {
		conn := new(recordingConn)
		view := viewer{server: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

		err := view.handleKey(keyEvent{base: shiftLeft, down: true})
		if err != nil {
			test.Fatal(err)
		}

		for range 2 {
			err = view.handleKey(keyEvent{base: entry.base, down: true, printable: true, mods: modifiers{left: true}})
			if err != nil {
				test.Fatal(err)
			}

			err = view.committedText(entry.text)
			if err != nil {
				test.Fatal(err)
			}
		}

		err = view.handleKey(keyEvent{base: shiftLeft})
		if err != nil {
			test.Fatal(err)
		}

		err = view.handleKey(keyEvent{base: entry.base, printable: true})
		if err != nil {
			test.Fatal(err)
		}

		checkKeys(test, conn, stroke{shiftLeft, true}, stroke{entry.want, true}, stroke{entry.want, true}, stroke{shiftLeft, false}, stroke{entry.want, false})
	}
}

func TestComposedTextAndFocusLoss(test *testing.T) {
	conn := new(recordingConn)
	view := viewer{server: &client{Conn: conn}, pressed: make(map[uint32]uint32)}

	send := func(base uint32, down bool) {
		test.Helper()

		err := view.handleKey(keyEvent{base: base, down: down, printable: true})
		if err != nil {
			test.Fatal(err)
		}
	}

	send(0xb4, true)
	send(0xb4, false)
	send('e', true)

	err := view.committedText("\u00e9")
	if err != nil {
		test.Fatal(err)
	}

	send('e', false)
	checkKeys(test, conn, stroke{0xe9, true}, stroke{0xe9, false})

	send('x', true)

	err = view.release()
	if err != nil {
		test.Fatal(err)
	}

	err = view.committedText("x")
	if err != nil {
		test.Fatal(err)
	}

	checkKeys(test, conn)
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
