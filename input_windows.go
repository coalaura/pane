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

func (view *viewer) poll() (bool, error) {
	for range 128 {
		var msg message

		ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)

		// PeekMessage can also dispatch focus and capture changes synchronously.
		if view.quit || msg.id == 0x12 {
			return false, errQuit
		}

		if view.lost {
			view.lost = false
			view.pick.dragging = false

			clear(view.keys)

			err := view.release()
			if err != nil {
				return false, err
			}
		}

		if view.regained {
			view.regained = false
			if !view.selecting {
				err := view.resetShift()
				if err != nil {
					return false, err
				}
			}
		}

		if view.captureLost {
			view.captureLost = false
			view.pick.dragging = false

			if view.mask != 0 {
				view.mask = 0

				err := view.server.pointer(view.last, 0)
				if err != nil {
					return false, err
				}
			}
		}

		if ok == 0 {
			break
		}

		switch msg.id {
		case wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp:
			err := view.keyMessage(msg)
			if err != nil {
				return false, err
			}
		case wmMoveMouse, wmLeftDown, wmLeftUp, wmRightDown, wmRightUp, wmMiddleDown, wmMiddleUp, wmWheel:
			err := view.mouseMessage(msg)
			if err != nil {
				return false, err
			}
		default:
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}

	redraw := view.redraw
	view.redraw = false

	return redraw, nil
}

func (view *viewer) mouseMessage(msg message) error {
	point := image.Pt(int(int16(msg.lParam)), int(int16(msg.lParam>>16)))

	placement := view.layout(view.source())
	if placement.dst.Empty() {
		return nil
	}

	if msg.id == wmWheel {
		if view.selecting {
			return nil
		}

		point := winPoint{int32(point.X), int32(point.Y)}
		screenToClient.Call(view.hwnd, uintptr(unsafe.Pointer(&point)))

		position := image.Pt(int(point.left), int(point.top))
		if !placement.strip.Empty() && placement.pixel(position).In(placement.strip) {
			return nil
		}

		view.wheelDelta += int(int16(msg.wParam >> 16))
		steps := view.wheelDelta / 120
		view.wheelDelta %= 120

		return view.wheel(placement, position, -steps)
	}

	if view.selecting {
		switch msg.id {
		case wmLeftDown:
			if view.pick.begin(placement, point) {
				view.title(view.pick.title())
				user.NewProc("SetCapture").Call(view.hwnd)
			}
		case wmMoveMouse:
			if view.pick.reviewing {
				return nil
			}

			view.pick.move(placement, point)
		case wmLeftUp:
			if view.pick.dragging {
				view.finishSelection(placement, point)
				user.NewProc("ReleaseCapture").Call()
			}
		}

		view.redraw = true

		return nil
	}

	button := 0

	switch msg.id {
	case wmLeftDown, wmLeftUp:
		button = 1
	case wmMiddleDown, wmMiddleUp:
		button = 2
	case wmRightDown, wmRightUp:
		button = 3
	}

	down := msg.id == wmLeftDown || msg.id == wmMiddleDown || msg.id == wmRightDown
	prev := view.mask

	err := view.mouse(placement, point, button, down)
	if err != nil {
		return err
	}

	if prev == 0 && view.mask != 0 {
		user.NewProc("SetCapture").Call(view.hwnd)
	}

	if prev != 0 && view.mask == 0 {
		user.NewProc("ReleaseCapture").Call()
	}

	return nil
}

func (view *viewer) keyMessage(msg message) error {
	down := msg.id == wmKeyDown || msg.id == wmSysKeyDown
	initial := down && msg.lParam&(1<<30) == 0

	switch msg.wParam {
	case 0x73: // Alt+F4
		if msg.lParam&(1<<29) != 0 && down {
			return errQuit
		}
	case 0x77:
		if initial {
			view.redraw = true
			clear(view.keys)
			user.NewProc("ReleaseCapture").Call()

			return view.selectMode(!view.selecting)
		}

		return nil
	case 0x78: // F9
		if initial {
			view.snap()
			view.redraw = true
		}

		return nil
	case 0x7a:
		if initial {
			view.toggleFullscreen()
			view.redraw = true
		}

		return nil
	case 0x1b:
		if initial && view.selecting {
			view.redraw = true
			user.NewProc("ReleaseCapture").Call()

			return view.selectMode(false)
		}
	}

	if down && !initial && !view.selecting && view.localRepeat(virtualKey(msg.wParam, (msg.lParam>>16)&255, msg.lParam&(1<<24) != 0)) {
		return nil
	}

	if view.selecting {
		if down {
			view.redraw = true

			return view.selectionKey(virtualKey(msg.wParam, (msg.lParam>>16)&255, msg.lParam&(1<<24) != 0), !initial)
		}

		return nil
	}

	if syntheticCtrl(msg) {
		return nil
	}

	var state [256]byte

	ok, _, err := keyboardState.Call(uintptr(unsafe.Pointer(&state[0])))
	if ok == 0 {
		return err
	}

	held := func(code byte) bool {
		return state[code]&128 != 0
	}

	mods := modifiers{left: held(0xa0), right: held(0xa1), caps: state[0x14]&1 != 0}
	scan := (msg.lParam >> 16) & 255
	extended := msg.lParam&(1<<24) != 0
	id := msg.wParam | (msg.lParam & 0x1ff0000)

	if msg.wParam == 0x12 && extended {
		return nil
	}

	if !down {
		keysym := view.keys[id]
		delete(view.keys, id)

		if keysym == 0 {
			return nil
		}

		return view.keyboard(keysym, false, mods)
	}

	keysym := virtualKey(msg.wParam, scan, extended)
	if keysym == 0 {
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

		count, _, _ := translateKey.Call(msg.wParam, scan, uintptr(unsafe.Pointer(&state[0])), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, lang)
		if int32(count) <= 0 || count > uintptr(len(buf)) {
			return nil
		}

		text := utf16.Decode(buf[:count])
		if altGr || len(text) != 1 || text[0] > 255 {
			return view.sendText(string(text))
		}

		keysym = uint32(text[0])
		if keysym < 32 {
			return nil
		}
	}

	old := view.keys[id]
	if old != 0 && old != keysym {
		err := view.keyboard(old, false, mods)
		if err != nil {
			return err
		}
	}

	view.keys[id] = keysym

	return view.keyboard(keysym, true, mods)
}

// Windows emits an extra left Ctrl before the extended right Alt on AltGr.
func syntheticCtrl(msg message) bool {
	if msg.wParam != 0x11 || msg.lParam&(1<<24) != 0 {
		return false
	}

	var next message

	ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&next)), 0, wmKeyDown, wmSysKeyUp, 0)
	return ok != 0 && next.timestamp == msg.timestamp && next.wParam == 0x12 && next.lParam&(1<<24) != 0 && next.lParam>>31&1 == msg.lParam>>31&1
}
