package main

import (
	"image"
	"unicode/utf16"
	"unsafe"
)

const (
	wmKeyDown    = 0x100
	wmKeyUp      = 0x101
	wmSysKeyDown = 0x104
	wmSysKeyUp   = 0x105
	wmMoveMouse  = 0x200
	wmLeftDown   = 0x201
	wmLeftUp     = 0x202
	wmRightDown  = 0x204
	wmRightUp    = 0x205
	wmMiddleDown = 0x207
	wmMiddleUp   = 0x208
	wmWheel      = 0x20a
)

var (
	peekMessage     = user.NewProc("PeekMessageW")
	dispatchMessage = user.NewProc("DispatchMessageW")
	keyboardState   = user.NewProc("GetKeyboardState")
	translateKey    = user.NewProc("ToUnicodeEx")
	keyboardLayout  = user.NewProc("GetKeyboardLayout")
)

func (v *viewer) poll() (bool, error) {
	for range 128 {
		var m message

		ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)

		// PeekMessage can also dispatch focus and capture changes synchronously.
		if v.quit || m.id == 0x12 {
			return false, errQuit
		}

		if v.lost {
			v.lost = false
			v.pick.dragging = false

			clear(v.keys)

			err := v.release()
			if err != nil {
				return false, err
			}
		}

		if v.regained {
			v.regained = false
			if !v.selecting {
				err := v.resetShift()
				if err != nil {
					return false, err
				}
			}
		}

		if v.captureLost {
			v.captureLost = false
			v.pick.dragging = false

			if v.mask != 0 {
				v.mask = 0

				err := v.c.pointer(v.last, 0)
				if err != nil {
					return false, err
				}
			}
		}

		if ok == 0 {
			break
		}

		switch m.id {
		case wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp:
			err := v.keyMessage(m)
			if err != nil {
				return false, err
			}
		case wmMoveMouse, wmLeftDown, wmLeftUp, wmRightDown, wmRightUp, wmMiddleDown, wmMiddleUp, wmWheel:
			err := v.mouseMessage(m)
			if err != nil {
				return false, err
			}
		default:
			dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}

	redraw := v.redraw
	v.redraw = false

	return redraw, nil
}

func (v *viewer) mouseMessage(m message) error {
	p := image.Pt(int(int16(m.l)), int(int16(m.l>>16)))

	l := v.layout(v.source())
	if l.dst.Empty() {
		return nil
	}

	if m.id == wmWheel {
		if v.selecting {
			return nil
		}

		point := winPoint{int32(p.X), int32(p.Y)}
		screenToClient.Call(v.hwnd, uintptr(unsafe.Pointer(&point)))

		v.wheelDelta += int(int16(m.w >> 16))
		steps := v.wheelDelta / 120
		v.wheelDelta %= 120

		return v.wheel(l, image.Pt(int(point.X), int(point.Y)), -steps)
	}

	if v.selecting {
		switch m.id {
		case wmLeftDown:
			if v.pick.begin(l, p) {
				v.title(v.pick.title())
				user.NewProc("SetCapture").Call(v.hwnd)
			}
		case wmMoveMouse:
			if v.pick.reviewing {
				return nil
			}

			v.pick.move(l, p)
		case wmLeftUp:
			if v.pick.dragging {
				v.finishSelection(l, p)
				user.NewProc("ReleaseCapture").Call()
			}
		}

		v.redraw = true

		return nil
	}

	button := 0

	switch m.id {
	case wmLeftDown, wmLeftUp:
		button = 1
	case wmMiddleDown, wmMiddleUp:
		button = 2
	case wmRightDown, wmRightUp:
		button = 3
	}

	down := m.id == wmLeftDown || m.id == wmMiddleDown || m.id == wmRightDown
	prev := v.mask

	err := v.mouse(l, p, button, down)
	if err != nil {
		return err
	}

	if prev == 0 && v.mask != 0 {
		user.NewProc("SetCapture").Call(v.hwnd)
	}

	if prev != 0 && v.mask == 0 {
		user.NewProc("ReleaseCapture").Call()
	}

	return nil
}

func (v *viewer) keyMessage(m message) error {
	down := m.id == wmKeyDown || m.id == wmSysKeyDown
	initial := down && m.l&(1<<30) == 0

	switch m.w {
	case 0x73: // Alt+F4
		if m.l&(1<<29) != 0 && down {
			return errQuit
		}
	case 0x77:
		if initial {
			v.redraw = true
			clear(v.keys)
			user.NewProc("ReleaseCapture").Call()

			return v.selectMode(!v.selecting)
		}

		return nil
	case 0x78: // F9
		if initial {
			v.snap()
			v.redraw = true
		}

		return nil
	case 0x7a:
		if initial {
			v.toggleFullscreen()
			v.redraw = true
		}

		return nil
	case 0x1b:
		if initial && v.selecting {
			v.redraw = true
			user.NewProc("ReleaseCapture").Call()

			return v.selectMode(false)
		}
	}

	if down && !initial && !v.selecting && v.localRepeat(virtualKey(m.w, (m.l>>16)&255, m.l&(1<<24) != 0)) {
		return nil
	}

	if v.selecting {
		if down {
			v.redraw = true

			return v.selectionKey(virtualKey(m.w, (m.l>>16)&255, m.l&(1<<24) != 0), !initial)
		}

		return nil
	}

	if syntheticCtrl(m) {
		return nil
	}

	var state [256]byte

	ok, _, err := keyboardState.Call(uintptr(unsafe.Pointer(&state[0])))
	if ok == 0 {
		return err
	}

	held := func(k byte) bool {
		return state[k]&128 != 0
	}

	mods := modifiers{left: held(0xa0), right: held(0xa1), caps: state[0x14]&1 != 0}
	scan := (m.l >> 16) & 255
	extended := m.l&(1<<24) != 0
	id := m.w | (m.l & 0x1ff0000)

	if m.w == 0x12 && extended {
		return nil
	}

	if !down {
		k := v.keys[id]
		delete(v.keys, id)

		if k == 0 {
			return nil
		}

		return v.keyboard(k, false, mods)
	}

	k := virtualKey(m.w, scan, extended)
	if k == 0 {
		// AltGr needs the full keyboard state; Ctrl shortcuts need the base letter.
		altGr := held(0xa5)
		if !altGr {
			modifiers := []byte{0x11, 0x12, 0xa2, 0xa3, 0xa4, 0xa5}

			for _, vk := range modifiers {
				state[vk] = 0
			}
		}

		var buf [16]uint16

		lang, _, _ := keyboardLayout.Call(0)

		n, _, _ := translateKey.Call(m.w, scan, uintptr(unsafe.Pointer(&state[0])), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, lang)
		if int32(n) <= 0 || n > uintptr(len(buf)) {
			return nil
		}

		text := utf16.Decode(buf[:n])
		if altGr || len(text) != 1 || text[0] > 255 {
			return v.sendText(string(text))
		}

		k = uint32(text[0])
		if k < 32 {
			return nil
		}
	}

	old := v.keys[id]
	if old != 0 && old != k {
		err := v.keyboard(old, false, mods)
		if err != nil {
			return err
		}
	}

	v.keys[id] = k

	return v.keyboard(k, true, mods)
}

// Windows emits an extra left Ctrl before the extended right Alt on AltGr.
func syntheticCtrl(m message) bool {
	if m.w != 0x11 || m.l&(1<<24) != 0 {
		return false
	}

	var next message

	ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&next)), 0, wmKeyDown, wmSysKeyUp, 0)
	return ok != 0 && next.timestamp == m.timestamp && next.w == 0x12 && next.l&(1<<24) != 0 && next.l>>31&1 == m.l>>31&1
}
