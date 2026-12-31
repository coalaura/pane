package main

import (
	"unicode"
	"unicode/utf8"
)

type altGrState struct {
	held    bool
	waiting bool
	base    uint32
	german  bool
}

type keyEvent struct {
	base                              uint32
	down, selector, active, printable bool
	mods                              modifiers
}

var germanFallback = map[uint32]string{
	'q': "@", 'e': "€", '7': "{", '8': "[", '9': "]", '0': "}", '<': "|", '+': "~", 'm': "µ",
}

func (view *viewer) handleKey(event keyEvent) error {
	base := event.base
	down := event.down
	altGr := &view.altGr

	// A dead key may have no text event. The next printable key will
	// receive the composed text, so never send the dead key's base symbol.
	if down || base == view.pendingText.base {
		view.pendingText = keyEvent{}
	}

	// SDL may omit the AltGr text event normally delivered before the next key.
	if altGr.waiting && (down || base == altGr.base || event.selector) {
		err := view.finishAltGr()
		if err != nil {
			return err
		}
	}

	if event.selector {
		altGr.held = down

		return nil
	}

	if down && event.printable {
		if altGr.held || event.active {
			altGr.base = base
			altGr.waiting = true

			return nil
		}

		// SDL key codes omit the active layout's Shift level. Shortcuts
		// still need the physical key even when SDL suppresses text input.
		if !view.shortcutHeld() {
			view.pendingText = event

			return nil
		}
	}

	return view.keyboard(base, down, event.mods)
}

func (view *viewer) shortcutHeld() bool {
	modifiers := [...]uint32{0xffe3, 0xffe4, 0xffe9, 0xffea, 0xffeb, 0xffec}

	for _, modifier := range modifiers {
		if _, held := view.pressed[modifier]; held {
			return true
		}
	}

	return false
}

func (view *viewer) finishAltGr() error {
	base := view.altGr.base

	view.altGr.waiting = false
	if view.altGr.german {
		if ch, ok := germanFallback[base]; ok {
			return view.sendText(ch)
		}
	}

	if base == 'ß' {
		return view.sendText("\\")
	}

	if base == 0 {
		return nil
	}

	events := [...]stroke{{0xffea, true}, {base, true}, {base, false}, {0xffea, false}}

	for _, event := range events {
		err := view.server.key(event.key, event.down)
		if err != nil {
			return err
		}
	}

	return nil
}

func (view *viewer) committedText(text string) error {
	if text == "" {
		return nil
	}

	if view.altGr.waiting {
		view.altGr.waiting = false

		return view.sendText(text)
	}

	event := view.pendingText
	if !event.printable {
		return nil
	}

	view.pendingText = keyEvent{}

	character, size := utf8.DecodeRuneInString(text)
	if event.base == 0 || size != len(text) || unicode.IsControl(character) {
		return view.sendText(text)
	}

	return view.resolvedKey(event.base, textKeysym(character), true, event.mods)
}

// Held modifiers could turn text into a remote shortcut (RFC 6143, 7.5.4).
func (view *viewer) sendText(text string) error {
	modifierKeys := [...]uint32{shiftLeft, shiftRight, 0xffe3, 0xffe4, 0xffe9, 0xffea}
	held := make([]uint32, 0, len(modifierKeys))

	for _, keysym := range modifierKeys {
		if _, ok := view.pressed[keysym]; ok {
			err := view.server.key(keysym, false)
			if err != nil {
				return err
			}

			held = append(held, keysym)
		}
	}

	for _, character := range text {
		if unicode.IsControl(character) {
			continue
		}

		keysym := textKeysym(character)

		err := view.server.key(keysym, true)
		if err != nil {
			return err
		}

		err = view.server.key(keysym, false)
		if err != nil {
			return err
		}
	}

	for _, keysym := range held {
		err := view.server.key(keysym, true)
		if err != nil {
			return err
		}
	}

	return nil
}

func textKeysym(character rune) uint32 {
	if character > 255 && character != 0x20ac {
		return 0x01000000 | uint32(character)
	}

	return uint32(character)
}
