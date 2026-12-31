package main

import "unicode"

const (
	shiftLeft  uint32 = 0xffe1
	shiftRight uint32 = 0xffe2
	capsLock   uint32 = 0xffe5
)

type stroke struct {
	key  uint32
	down bool
}

type modifiers struct {
	left, right, caps bool
}

// A previous connection may have left Shift pressed on the server.
func (view *viewer) resetShift() error {
	shifts := [...]uint32{shiftLeft, shiftRight}

	for _, keysym := range shifts {
		delete(view.pressed, keysym)

		err := view.server.key(keysym, false)
		if err != nil {
			return err
		}
	}

	return nil
}

func (view *viewer) syncShift(keysym uint32, down bool) error {
	_, held := view.pressed[keysym]
	if held == down {
		return nil
	}

	if down {
		view.pressed[keysym] = keysym
	} else {
		delete(view.pressed, keysym)
	}

	return view.server.key(keysym, down)
}

func (view *viewer) keyboard(base uint32, down bool, mods modifiers) error {
	return view.resolvedKey(base, letterCase(base, mods), down, mods)
}

func (view *viewer) resolvedKey(base, keysym uint32, down bool, mods modifiers) error {
	if base == shiftLeft || base == shiftRight {
		if !down {
			delete(view.pressed, base)

			return view.server.key(base, false)
		}

		return view.syncShift(base, true)
	}

	// SDL's global state may already reflect later events.
	err := view.syncShift(shiftLeft, mods.left)
	if err != nil {
		return err
	}

	err = view.syncShift(shiftRight, mods.right)
	if err != nil {
		return err
	}

	// The keysym already encodes case (RFC 6143, 7.5.4).
	if base == 0 || base == capsLock {
		return nil
	}

	sent, held := view.pressed[base]

	if !down {
		if !held {
			return nil
		}

		delete(view.pressed, base)

		return view.server.key(sent, false)
	}

	if held && sent != keysym {
		err := view.server.key(sent, false)
		if err != nil {
			return err
		}
	}

	view.pressed[base] = keysym

	return view.server.key(keysym, true)
}

func letterCase(base uint32, mods modifiers) uint32 {
	if base > 255 || !unicode.IsLetter(rune(base)) {
		return base
	}

	character := unicode.ToLower(rune(base))

	if (mods.left || mods.right) != mods.caps {
		character = unicode.ToUpper(character)
	}

	if character > 255 {
		return 0x01000000 | uint32(character)
	}

	return uint32(character)
}
