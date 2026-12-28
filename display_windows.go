package main

import (
	"errors"
	"fmt"
	"image"
	"syscall"
	"time"
	"unsafe"
)

const (
	useDefault       = 0x80000000
	overlappedWindow = 0x00cf0000
	halftone         = 4
	srcCopy          = 0x00cc0020
	styleIndex       = ^uintptr(15) // GWL_STYLE
	decorations      = 0x00cf0000
	noMove           = 0x2
	noZOrder         = 0x4
	noActivate       = 0x10
	colorOnColor     = 3
	whiteBrush       = 0
)

type winPoint struct {
	X, Y int32
}

type winRect struct {
	left, top, right, bottom int32
}

type message struct {
	window    uintptr
	id        uint32
	w, l      uintptr
	timestamp uint32
	point     winPoint
	private   uint32
}

type windowClass struct {
	style                              uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}

type bitmapHeader struct {
	size               uint32
	width, height      int32
	planes, depth      uint16
	compression, bytes uint32
	xppm, yppm         int32
	colors, important  uint32
}

type display struct {
	hwnd, arrow, cursor                       uintptr
	state                                     cursorState
	remote                                    bool
	redraw, quit, lost, regained, captureLost bool
	fullscreen                                bool
	normalRect                                winRect
	normalStyle                               uintptr
	wheelDelta                                int
	frame, detail                             packedFrame
	keys                                      map[uintptr]uint32
}

type monitorInfo struct {
	size          uint32
	monitor, work winRect
	flags         uint32
}

type iconInfo struct {
	icon, x, y  uint32
	mask, color uintptr
}

// Win32 calls and callbacks run only on the locked UI thread.
var (
	kernel         = syscall.NewLazyDLL("kernel32.dll")
	user           = syscall.NewLazyDLL("user32.dll")
	gdi            = syscall.NewLazyDLL("gdi32.dll")
	defWindowProc  = user.NewProc("DefWindowProcW")
	getClientRect  = user.NewProc("GetClientRect")
	setCursor      = user.NewProc("SetCursor")
	destroyIcon    = user.NewProc("DestroyIcon")
	getCursorPos   = user.NewProc("GetCursorPos")
	screenToClient = user.NewProc("ScreenToClient")
	getDC          = user.NewProc("GetDC")
	releaseDC      = user.NewProc("ReleaseDC")
	fillRect       = user.NewProc("FillRect")
	stretchDIBits  = gdi.NewProc("StretchDIBits")
	activeDisplay  *display
)

var viewerCallback = syscall.NewCallback(windowProc)

func (d *display) open(_, src image.Rectangle) error {
	dpi := user.NewProc("SetProcessDpiAwarenessContext")
	if dpi.Find() == nil {
		dpi.Call(^uintptr(3))
	} else {
		user.NewProc("SetProcessDPIAware").Call()
	}

	name, _ := syscall.UTF16PtrFromString("pane.viewer")
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)

	d.arrow, _, _ = user.NewProc("LoadCursorW").Call(0, 32512)

	class := windowClass{proc: viewerCallback, instance: instance, name: name}

	atom, _, err := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 && !errors.Is(err, syscall.Errno(1410)) { // ERROR_CLASS_ALREADY_EXISTS
		return fmt.Errorf("register window: %w", err)
	}

	h, _, err := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), overlappedWindow, useDefault, useDefault, defaultWidth, defaultHeight, 0, 0, instance, 0)
	if h == 0 {
		return fmt.Errorf("create window: %w", err)
	}

	d.hwnd = h
	activeDisplay = d

	d.keys = make(map[uintptr]uint32)
	d.redraw = true
	d.fitWindow(src, defaultSize)

	user.NewProc("ShowWindow").Call(h, 5)

	return nil
}

func (d *display) close() {
	if d.hwnd == 0 {
		return
	}

	activeDisplay = nil
	setCursor.Call(d.arrow)

	if d.cursor != 0 {
		destroyIcon.Call(d.cursor)
	}

	user.NewProc("DestroyWindow").Call(d.hwnd)
}

func (d *display) title(title string) {
	s, _ := syscall.UTF16PtrFromString(title)
	user.NewProc("SetWindowTextW").Call(d.hwnd, uintptr(unsafe.Pointer(s)))
}

func (d *display) layout(src image.Rectangle) layout {
	var r winRect

	getClientRect.Call(d.hwnd, uintptr(unsafe.Pointer(&r)))

	size := image.Pt(int(r.right), int(r.bottom))
	return fit(src, size, size)
}

func (v *viewer) upload(c *client, dirty image.Rectangle) error {
	v.frame.update(c, v.source(), dirty)

	return nil
}

func (d *display) draw(l layout, selection image.Rectangle, m lens) error {
	// The frame can still belong to the previous crop.
	if l.dst.Empty() || d.frame.source != l.src {
		return nil
	}

	dc, _, err := getDC.Call(d.hwnd)
	if dc == 0 {
		return err
	}

	defer releaseDC.Call(d.hwnd, dc)

	// Buffer the lens and desktop together to avoid flicker.
	if !m.box.Empty() {
		buffer, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
		if buffer != 0 {
			defer gdi.NewProc("DeleteDC").Call(buffer)

			surface, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(l.output.X), uintptr(l.output.Y))
			if surface != 0 {
				defer gdi.NewProc("DeleteObject").Call(surface)

				old, _, _ := gdi.NewProc("SelectObject").Call(buffer, surface)

				defer gdi.NewProc("SelectObject").Call(buffer, old)
				defer gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(l.output.X), uintptr(l.output.Y), buffer, 0, 0, srcCopy)

				dc = buffer
			}
		}
	}

	// Clear only the bars. Clearing the image before every copy flickers.
	black, _, _ := gdi.NewProc("GetStockObject").Call(4)
	dest := l.dst

	bars := []image.Rectangle{
		image.Rect(0, 0, l.output.X, dest.Min.Y),
		image.Rect(0, dest.Max.Y, l.output.X, l.output.Y),
		image.Rect(0, dest.Min.Y, dest.Min.X, dest.Max.Y),
		image.Rect(dest.Max.X, dest.Min.Y, l.output.X, dest.Max.Y),
	}

	for _, r := range bars {
		if r.Empty() {
			continue
		}

		bar := nativeRect(r)
		fillRect.Call(dc, uintptr(unsafe.Pointer(&bar)), black)
	}

	gdi.NewProc("SetStretchBltMode").Call(dc, halftone)
	gdi.NewProc("SetBrushOrgEx").Call(dc, 0, 0, 0)

	err = d.frame.draw(dc, dest, "desktop")
	if err != nil {
		return err
	}

	r := selection.Intersect(dest)
	if !r.Empty() {
		box := nativeRect(r)
		user.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&box)))
	}

	if !m.box.Empty() {
		return d.drawLens(dc, black, m)
	}

	return nil
}

func (d *display) toggleFullscreen() {
	var r winRect

	style := d.normalStyle

	if !d.fullscreen {
		mon, _, _ := user.NewProc("MonitorFromWindow").Call(d.hwnd, 2)

		var info monitorInfo

		info.size = uint32(unsafe.Sizeof(info))

		ok, _, _ := user.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			return
		}

		user.NewProc("GetWindowRect").Call(d.hwnd, uintptr(unsafe.Pointer(&d.normalRect)))

		d.normalStyle, _, _ = user.NewProc("GetWindowLongW").Call(d.hwnd, styleIndex)

		style = d.normalStyle &^ decorations

		r = info.monitor
	} else {
		r = d.normalRect
	}

	d.fullscreen = !d.fullscreen

	user.NewProc("SetWindowLongW").Call(d.hwnd, styleIndex, style)
	user.NewProc("SetWindowPos").Call(d.hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x24)
}

func (d *display) applyCursor() {
	cursor := d.arrow

	if d.remote {
		cursor = d.cursor
	}

	setCursor.Call(cursor)
}

func (v *viewer) updateCursor(next *cursorShape) (bool, error) {
	if v.localCursor {
		return false, nil
	}

	old := v.cursor

	changed := !v.c.serverCursor && v.state.advance(next, time.Now())
	if changed {
		v.cursor = 0
		if v.state.shape != nil {
			v.cursor = makeCursor(v.state.shape)
		}
	}

	var p winPoint

	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	screen := uint64(uint32(p.X)) | uint64(uint32(p.Y))<<32
	under, _, _ := user.NewProc("WindowFromPoint").Call(uintptr(screen))
	screenToClient.Call(v.hwnd, uintptr(unsafe.Pointer(&p)))
	_, inside := v.layout(v.crop).remote(image.Pt(int(p.X), int(p.Y)), false)

	remote := (v.c.serverCursor || v.cursor != 0) && !v.selecting && inside && under == v.hwnd
	if changed || remote != v.remote {
		v.remote = remote
		if inside || under == v.hwnd {
			v.applyCursor()
		}

		if v.c.debugCursor {
			fmt.Printf("cursor: local pointer visible=%t\n", !remote)
		}
	}

	if old != 0 && old != v.cursor {
		destroyIcon.Call(old)
	}

	return false, nil
}

func (r winRect) size() image.Point {
	return image.Pt(int(r.right-r.left), int(r.bottom-r.top))
}

// The title bar and border sizes depend on the window's current DPI.
func (d *display) fitWindow(src image.Rectangle, limit sizeLimit) {
	if d.fullscreen {
		return
	}

	zoomed, _, _ := user.NewProc("IsZoomed").Call(d.hwnd)
	if zoomed != 0 {
		return
	}

	iconic, _, _ := user.NewProc("IsIconic").Call(d.hwnd)
	if iconic != 0 {
		return
	}

	var (
		outer  winRect
		client winRect
	)

	ok, _, _ := user.NewProc("GetWindowRect").Call(d.hwnd, uintptr(unsafe.Pointer(&outer)))
	if ok == 0 {
		return
	}

	ok, _, _ = getClientRect.Call(d.hwnd, uintptr(unsafe.Pointer(&client)))
	if ok == 0 {
		return
	}

	frame := outer.size().Sub(client.size())
	bounds := image.Pt(defaultWidth, defaultHeight).Sub(frame)

	if limit == currentSize {
		bounds = client.size()
	}

	size := windowSize(src, bounds)
	if size.X <= 0 || size.Y <= 0 {
		return
	}

	size = size.Add(frame)

	user.NewProc("SetWindowPos").Call(d.hwnd, 0, 0, 0, uintptr(size.X), uintptr(size.Y), noMove|noZOrder|noActivate)
}

func (d *display) mousePosition() image.Point {
	var p winPoint

	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	screenToClient.Call(d.hwnd, uintptr(unsafe.Pointer(&p)))

	return image.Pt(int(p.X), int(p.Y))
}

func (d *display) drawLens(dc, black uintptr, m lens) error {
	// The decoder may already be writing to the client's framebuffer.
	bounds := image.Rectangle{Max: d.frame.source.Size()}
	src := m.src.Sub(d.frame.source.Min)

	d.detail.update(&client{bounds: bounds, pixels: d.frame.pixels}, src, src)

	bg := nativeRect(m.box.Inset(-2))
	fillRect.Call(dc, uintptr(unsafe.Pointer(&bg)), black)

	gdi.NewProc("SetStretchBltMode").Call(dc, colorOnColor)

	err := d.detail.draw(dc, m.dst, "magnifier")
	if err != nil {
		return err
	}

	white, _, _ := gdi.NewProc("GetStockObject").Call(whiteBrush)
	frame := user.NewProc("FrameRect")

	for _, mark := range m.marks() {
		outline := nativeRect(mark.Inset(-1))
		r := nativeRect(mark)

		frame.Call(dc, uintptr(unsafe.Pointer(&outline)), black)
		frame.Call(dc, uintptr(unsafe.Pointer(&r)), white)
	}

	return nil
}

func (frame *packedFrame) draw(dc uintptr, dest image.Rectangle, name string) error {
	size := frame.source.Size()
	header := bitmap(size.X, size.Y)

	x := uintptr(dest.Min.X)
	y := uintptr(dest.Min.Y)

	width := uintptr(dest.Dx())
	height := uintptr(dest.Dy())

	pixels := &frame.pixels[0]

	lines, _, err := stretchDIBits.Call(dc, x, y, width, height, 0, 0, uintptr(size.X), uintptr(size.Y), uintptr(unsafe.Pointer(pixels)), uintptr(unsafe.Pointer(&header)), 0, srcCopy)
	if int32(lines) == -1 {
		return fmt.Errorf("draw %s: %w", name, err)
	}

	return nil
}

func bitmap(w, h int) bitmapHeader {
	return bitmapHeader{size: 40, width: int32(w), height: -int32(h), planes: 1, depth: 32}
}

func windowProc(hwnd, id, w, l uintptr) uintptr {
	d := activeDisplay
	if d != nil && d.hwnd == hwnd {
		switch id {
		case 0x10: // WM_CLOSE
			d.quit = true

			return 0
		case 0x0f: // WM_PAINT
			user.NewProc("ValidateRect").Call(hwnd, 0)
			d.redraw = true

			return 0
		case 0x14: // WM_ERASEBKGND
			return 1
		case 5: // WM_SIZE
			d.redraw = true
		case 8:
			d.lost = true
		case 7:
			d.regained = true
		case 0x215:
			d.captureLost = true
		case 0x20: // WM_SETCURSOR
			if uint16(l) == 1 {
				d.applyCursor()

				return 1
			}
		}
	}

	ret, _, _ := defWindowProc.Call(hwnd, id, w, l)
	return ret
}

// CreateIconIndirect copies the bitmaps, so they can be released immediately.
func makeCursor(shape *cursorShape) uintptr {
	w := shape.size.X
	h := shape.size.Y

	header := bitmap(w, h)

	var ptr unsafe.Pointer

	color, _, _ := gdi.NewProc("CreateDIBSection").Call(0, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&ptr)), 0, 0)
	if color == 0 {
		return 0
	}

	defer gdi.NewProc("DeleteObject").Call(color)

	bgra := unsafe.Slice((*byte)(ptr), len(shape.pixels))
	copy(bgra, shape.pixels)

	for i := 0; i < len(bgra); i += 4 {
		if bgra[i+3] == 0 {
			clear(bgra[i : i+4])
		}
	}

	mask, _, _ := gdi.NewProc("CreateBitmap").Call(uintptr(w), uintptr(h), 1, 1, 0)
	if mask == 0 {
		return 0
	}

	defer gdi.NewProc("DeleteObject").Call(mask)

	info := iconInfo{0, uint32(shape.hot.X), uint32(shape.hot.Y), mask, color}

	cursor, _, _ := user.NewProc("CreateIconIndirect").Call(uintptr(unsafe.Pointer(&info)))
	return cursor
}

func nativeRect(r image.Rectangle) winRect {
	return winRect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
}
