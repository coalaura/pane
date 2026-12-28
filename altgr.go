package main

import "unicode"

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

func (v *viewer) handleKey(e keyEvent) error {
	base := e.base
	down := e.down
	a := &v.altGr

	// SDL may omit the AltGr text event normally delivered before the next key.
	if a.waiting && (down || base == a.base || e.selector) {
		err := v.finishAltGr()
		if err != nil {
			return err
		}
	}

	if e.selector {
		a.held = down

		return nil
	}

	if down && e.printable && (a.held || e.active) {
		a.base = base
		a.waiting = true

		return nil
	}

	return v.keyboard(base, down, e.mods)
}

func (v *viewer) finishAltGr() error {
	base := v.altGr.base

	v.altGr.waiting = false
	if v.altGr.german {
		if ch, ok := germanFallback[base]; ok {
			return v.sendText(ch)
		}
	}

	if base == 'ß' {
		return v.sendText("\\")
	}

	if base == 0 {
		return nil
	}

	events := [...]stroke{{0xffea, true}, {base, true}, {base, false}, {0xffea, false}}

	for _, event := range events {
		err := v.c.key(event.key, event.down)
		if err != nil {
			return err
		}
	}

	return nil
}

func (v *viewer) committedText(text string) error {
	if !v.altGr.waiting || text == "" {
		return nil
	}

	v.altGr.waiting = false

	return v.sendText(text)
}

// Held modifiers could turn text into a remote shortcut (RFC 6143, 7.5.4).
func (v *viewer) sendText(text string) error {
	modifierKeys := [...]uint32{shiftLeft, shiftRight, 0xffe3, 0xffe4, 0xffe9, 0xffea}
	held := make([]uint32, 0, len(modifierKeys))

	for _, k := range modifierKeys {
		if _, ok := v.pressed[k]; ok {
			err := v.c.key(k, false)
			if err != nil {
				return err
			}

			held = append(held, k)
		}
	}

	for _, r := range text {
		if unicode.IsControl(r) {
			continue
		}

		k := uint32(r)
		if k > 255 && k != 0x20ac {
			k |= 0x01000000
		}

		err := v.c.key(k, true)
		if err != nil {
			return err
		}

		err = v.c.key(k, false)
		if err != nil {
			return err
		}
	}

	for _, k := range held {
		err := v.c.key(k, true)
		if err != nil {
			return err
		}
	}

	return nil
}
