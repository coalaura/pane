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
func (v *viewer) resetShift() error {
	shifts := [...]uint32{shiftLeft, shiftRight}

	for _, k := range shifts {
		delete(v.pressed, k)

		err := v.c.key(k, false)
		if err != nil {
			return err
		}
	}

	return nil
}

func (v *viewer) syncShift(k uint32, down bool) error {
	_, held := v.pressed[k]
	if held == down {
		return nil
	}

	if down {
		v.pressed[k] = k
	} else {
		delete(v.pressed, k)
	}

	return v.c.key(k, down)
}

func (v *viewer) keyboard(base uint32, down bool, mods modifiers) error {
	if base == shiftLeft || base == shiftRight {
		if !down {
			delete(v.pressed, base)

			return v.c.key(base, false)
		}

		return v.syncShift(base, true)
	}

	// SDL's global state may already reflect later events.
	err := v.syncShift(shiftLeft, mods.left)
	if err != nil {
		return err
	}

	err = v.syncShift(shiftRight, mods.right)
	if err != nil {
		return err
	}

	// The keysym already encodes case (RFC 6143, 7.5.4).
	if base == 0 || base == capsLock {
		return nil
	}

	sent, held := v.pressed[base]

	if !down {
		if !held {
			return nil
		}

		delete(v.pressed, base)

		return v.c.key(sent, false)
	}

	k := letterCase(base, mods)
	if held && sent != k {
		err := v.c.key(sent, false)
		if err != nil {
			return err
		}
	}

	v.pressed[base] = k

	return v.c.key(k, true)
}

func letterCase(base uint32, mods modifiers) uint32 {
	if base > 255 || !unicode.IsLetter(rune(base)) {
		return base
	}

	r := unicode.ToLower(rune(base))

	if (mods.left || mods.right) != mods.caps {
		r = unicode.ToUpper(r)
	}

	if r > 255 {
		return 0x01000000 | uint32(r)
	}

	return uint32(r)
}
