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
	dcBrush          = 18
)

type winPoint struct {
	left, top int32
}

type winRect struct {
	left, top, right, bottom int32
}

type message struct {
	window         uintptr
	id             uint32
	wParam, lParam uintptr
	timestamp      uint32
	point          winPoint
	private        uint32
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
	shortcuts                                 shortcutStrip
	keys                                      map[uintptr]uint32
}

type monitorInfo struct {
	size          uint32
	monitor, work winRect
	flags         uint32
}

type iconInfo struct {
	icon, hotspotX, hotspotY uint32
	mask, color              uintptr
}

// Win32 calls and callbacks run only on the locked UI thread.
var (
	kernel         = syscall.NewLazyDLL("kernel32.dll")
	user           = syscall.NewLazyDLL("user32.dll")
	gdi            = syscall.NewLazyDLL("gdi32.dll")
	defWindowProc  = user.NewProc("DefWindowProcW")
	getClientRect  = user.NewProc("GetClientRect")
	getWindowDPI   = user.NewProc("GetDpiForWindow")
	setCursor      = user.NewProc("SetCursor")
	destroyIcon    = user.NewProc("DestroyIcon")
	getCursorPos   = user.NewProc("GetCursorPos")
	screenToClient = user.NewProc("ScreenToClient")
	getDC          = user.NewProc("GetDC")
	releaseDC      = user.NewProc("ReleaseDC")
	fillRect       = user.NewProc("FillRect")
	frameRect      = user.NewProc("FrameRect")
	getStockObject = gdi.NewProc("GetStockObject")
	setBrushColor  = gdi.NewProc("SetDCBrushColor")
	stretchDIBits  = gdi.NewProc("StretchDIBits")
	activeDisplay  *display
)

var viewerCallback = syscall.NewCallback(windowProc)

func (screen *display) open(_, src image.Rectangle) error {
	dpi := user.NewProc("SetProcessDpiAwarenessContext")
	if dpi.Find() == nil {
		dpi.Call(^uintptr(3))
	} else {
		user.NewProc("SetProcessDPIAware").Call()
	}

	name, _ := syscall.UTF16PtrFromString("pane.viewer")
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)

	screen.arrow, _, _ = user.NewProc("LoadCursorW").Call(0, 32512)

	// Use the same first icon group as the Gio launcher.
	appIcon, _, _ := user.NewProc("LoadIconW").Call(instance, 1)
	class := windowClass{icon: appIcon, proc: viewerCallback, instance: instance, name: name}

	atom, _, err := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 && !errors.Is(err, syscall.Errno(1410)) { // ERROR_CLASS_ALREADY_EXISTS
		return fmt.Errorf("register window: %w", err)
	}

	handle, _, err := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), overlappedWindow, useDefault, useDefault, defaultWidth, defaultHeight, 0, 0, instance, 0)
	if handle == 0 {
		return fmt.Errorf("create window: %w", err)
	}

	styleTitleBar(handle, false)

	screen.hwnd = handle
	activeDisplay = screen

	screen.keys = make(map[uintptr]uint32)
	screen.redraw = true
	screen.fitWindow(src, defaultSize)

	user.NewProc("ShowWindow").Call(handle, 5)

	return nil
}

func (screen *display) close() {
	if screen.hwnd == 0 {
		return
	}

	activeDisplay = nil
	setCursor.Call(screen.arrow)

	if screen.cursor != 0 {
		destroyIcon.Call(screen.cursor)
	}

	user.NewProc("DestroyWindow").Call(screen.hwnd)
}

func (screen *display) title(title string) {
	caption, _ := syscall.UTF16PtrFromString(title)
	user.NewProc("SetWindowTextW").Call(screen.hwnd, uintptr(unsafe.Pointer(caption)))
}

func (screen *display) dimensions() (image.Point, image.Point, int) {
	var rect winRect

	getClientRect.Call(screen.hwnd, uintptr(unsafe.Pointer(&rect)))

	size := rect.size()

	return size, size, screen.shortcutTextSize()
}

func (screen *display) shortcutTextSize() int {
	if getWindowDPI.Find() == nil {
		dpi, _, _ := getWindowDPI.Call(screen.hwnd)
		if dpi != 0 {
			return (shortcutTextSize*int(dpi) + 48) / 96
		}
	}

	return shortcutTextSize
}

func (view *viewer) upload(server *client, dirty image.Rectangle) error {
	view.frame.update(server, view.source(), dirty)

	return nil
}

func (screen *display) draw(placement layout, selection image.Rectangle, detail lens, mode shortcutMode) error {
	// The frame can still belong to the previous crop.
	hasFrame := !placement.dst.Empty() && screen.frame.source == placement.src
	if !hasFrame && placement.strip.Empty() {
		return nil
	}

	dc, _, err := getDC.Call(screen.hwnd)
	if dc == 0 {
		return err
	}

	defer releaseDC.Call(screen.hwnd, dc)

	if !hasFrame {
		return screen.drawShortcuts(dc, placement.strip, mode)
	}

	// Buffer the lens and desktop together to avoid flicker.
	if !detail.box.Empty() {
		buffer, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
		if buffer != 0 {
			defer gdi.NewProc("DeleteDC").Call(buffer)

			surface, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(placement.output.X), uintptr(placement.output.Y))
			if surface != 0 {
				defer gdi.NewProc("DeleteObject").Call(surface)

				old, _, _ := gdi.NewProc("SelectObject").Call(buffer, surface)

				defer gdi.NewProc("SelectObject").Call(buffer, old)
				defer gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(placement.output.X), uintptr(placement.output.Y), buffer, 0, 0, srcCopy)

				dc = buffer
			}
		}
	}

	// Clear only the bars. Clearing the image before every copy flickers.
	black, _, _ := getStockObject.Call(4)
	dest := placement.dst

	bars := []image.Rectangle{
		image.Rect(0, placement.strip.Max.Y, placement.output.X, dest.Min.Y),
		image.Rect(0, dest.Max.Y, placement.output.X, placement.output.Y),
		image.Rect(0, dest.Min.Y, dest.Min.X, dest.Max.Y),
		image.Rect(dest.Max.X, dest.Min.Y, placement.output.X, dest.Max.Y),
	}

	for _, rect := range bars {
		if rect.Empty() {
			continue
		}

		bar := nativeRect(rect)
		fillRect.Call(dc, uintptr(unsafe.Pointer(&bar)), black)
	}

	gdi.NewProc("SetStretchBltMode").Call(dc, halftone)
	gdi.NewProc("SetBrushOrgEx").Call(dc, 0, 0, 0)

	err = screen.frame.draw(dc, dest, "desktop")
	if err != nil {
		return err
	}

	rect := selection.Intersect(dest)
	if !rect.Empty() {
		box := nativeRect(rect)
		brush, _, _ := getStockObject.Call(dcBrush)
		colorRef := uintptr(accent.R) | uintptr(accent.G)<<8 | uintptr(accent.B)<<16
		previous, _, _ := setBrushColor.Call(dc, colorRef)

		frameRect.Call(dc, uintptr(unsafe.Pointer(&box)), brush)
		setBrushColor.Call(dc, previous)
	}

	if !detail.box.Empty() {
		err := screen.drawLens(dc, black, detail)
		if err != nil {
			return err
		}
	}

	return screen.drawShortcuts(dc, placement.strip, mode)
}

func (screen *display) drawShortcuts(dc uintptr, bounds image.Rectangle, mode shortcutMode) error {
	if bounds.Empty() {
		return nil
	}

	pixels, _ := screen.shortcuts.paint(mode, bounds.Size())
	frame := packedFrame{source: pixels.Bounds(), pixels: pixels.Pix}

	return frame.draw(dc, bounds, "shortcuts")
}

func (screen *display) isFullscreen() bool {
	return screen.fullscreen
}

func (screen *display) toggleFullscreen() {
	var rect winRect

	style := screen.normalStyle

	if !screen.fullscreen {
		mon, _, _ := user.NewProc("MonitorFromWindow").Call(screen.hwnd, 2)

		var info monitorInfo

		info.size = uint32(unsafe.Sizeof(info))

		ok, _, _ := user.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			return
		}

		user.NewProc("GetWindowRect").Call(screen.hwnd, uintptr(unsafe.Pointer(&screen.normalRect)))

		screen.normalStyle, _, _ = user.NewProc("GetWindowLongW").Call(screen.hwnd, styleIndex)

		style = screen.normalStyle &^ decorations

		rect = info.monitor
	} else {
		rect = screen.normalRect
	}

	screen.fullscreen = !screen.fullscreen

	user.NewProc("SetWindowLongW").Call(screen.hwnd, styleIndex, style)
	user.NewProc("SetWindowPos").Call(screen.hwnd, 0, uintptr(rect.left), uintptr(rect.top), uintptr(rect.right-rect.left), uintptr(rect.bottom-rect.top), 0x24)
}

func (screen *display) applyCursor() {
	cursor := screen.arrow

	if screen.remote {
		cursor = screen.cursor
	}

	setCursor.Call(cursor)
}

func (view *viewer) updateCursor(next *cursorShape) (bool, error) {
	if view.localCursor {
		return false, nil
	}

	old := view.cursor

	changed := !view.server.serverCursor && view.state.advance(next, time.Now())
	if changed {
		view.cursor = 0
		if view.state.shape != nil {
			view.cursor = makeCursor(view.state.shape)
		}
	}

	var point winPoint

	getCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	screen := uint64(uint32(point.left)) | uint64(uint32(point.top))<<32
	under, _, _ := user.NewProc("WindowFromPoint").Call(uintptr(screen))
	screenToClient.Call(view.hwnd, uintptr(unsafe.Pointer(&point)))
	_, inside := view.layout(view.crop).remote(image.Pt(int(point.left), int(point.top)), false)

	remote := (view.server.serverCursor || view.cursor != 0) && !view.selecting && inside && under == view.hwnd
	if changed || remote != view.remote {
		view.remote = remote
		if inside || under == view.hwnd {
			view.applyCursor()
		}

		if view.server.debugCursor {
			fmt.Printf("cursor: local pointer visible=%t\n", !remote)
		}
	}

	if old != 0 && old != view.cursor {
		destroyIcon.Call(old)
	}

	return false, nil
}

func (rect winRect) size() image.Point {
	return image.Pt(int(rect.right-rect.left), int(rect.bottom-rect.top))
}

// The title bar and border sizes depend on the window's current DPI.
func (screen *display) fitWindow(src image.Rectangle, limit sizeLimit) {
	if screen.fullscreen {
		return
	}

	zoomed, _, _ := user.NewProc("IsZoomed").Call(screen.hwnd)
	if zoomed != 0 {
		return
	}

	iconic, _, _ := user.NewProc("IsIconic").Call(screen.hwnd)
	if iconic != 0 {
		return
	}

	var (
		outer  winRect
		client winRect
	)

	ok, _, _ := user.NewProc("GetWindowRect").Call(screen.hwnd, uintptr(unsafe.Pointer(&outer)))
	if ok == 0 {
		return
	}

	ok, _, _ = getClientRect.Call(screen.hwnd, uintptr(unsafe.Pointer(&client)))
	if ok == 0 {
		return
	}

	frame := outer.size().Sub(client.size())
	bounds := image.Pt(defaultWidth, defaultHeight).Sub(frame)

	if limit == currentSize {
		bounds = client.size()
	}

	size := screen.shortcuts.windowSize(src, bounds, screen.shortcutTextSize())
	if size.X <= 0 || size.Y <= 0 {
		return
	}

	size = size.Add(frame)

	user.NewProc("SetWindowPos").Call(screen.hwnd, 0, 0, 0, uintptr(size.X), uintptr(size.Y), noMove|noZOrder|noActivate)
}

func (screen *display) mousePosition() image.Point {
	var point winPoint

	getCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	screenToClient.Call(screen.hwnd, uintptr(unsafe.Pointer(&point)))

	return image.Pt(int(point.left), int(point.top))
}

func (screen *display) drawLens(dc, black uintptr, detail lens) error {
	// The decoder may already be writing to the client's framebuffer.
	bounds := image.Rectangle{Max: screen.frame.source.Size()}
	src := detail.src.Sub(screen.frame.source.Min)

	screen.detail.update(&client{bounds: bounds, pixels: screen.frame.pixels}, src, src)

	bg := nativeRect(detail.box.Inset(-2))
	fillRect.Call(dc, uintptr(unsafe.Pointer(&bg)), black)

	gdi.NewProc("SetStretchBltMode").Call(dc, colorOnColor)

	err := screen.detail.draw(dc, detail.dst, "magnifier")
	if err != nil {
		return err
	}

	white, _, _ := getStockObject.Call(whiteBrush)

	for _, mark := range detail.marks() {
		outline := nativeRect(mark.Inset(-1))
		rect := nativeRect(mark)

		frameRect.Call(dc, uintptr(unsafe.Pointer(&outline)), black)
		frameRect.Call(dc, uintptr(unsafe.Pointer(&rect)), white)
	}

	return nil
}

func (frame *packedFrame) draw(dc uintptr, dest image.Rectangle, name string) error {
	size := frame.source.Size()
	header := bitmap(size.X, size.Y)

	left := uintptr(dest.Min.X)
	top := uintptr(dest.Min.Y)

	width := uintptr(dest.Dx())
	height := uintptr(dest.Dy())

	pixels := &frame.pixels[0]

	lines, _, err := stretchDIBits.Call(dc, left, top, width, height, 0, 0, uintptr(size.X), uintptr(size.Y), uintptr(unsafe.Pointer(pixels)), uintptr(unsafe.Pointer(&header)), 0, srcCopy)
	if int32(lines) == -1 {
		return fmt.Errorf("draw %s: %w", name, err)
	}

	return nil
}

func bitmap(pixelWidth, pixelHeight int) bitmapHeader {
	return bitmapHeader{size: 40, width: int32(pixelWidth), height: -int32(pixelHeight), planes: 1, depth: 32}
}

func windowProc(hwnd, id, wParam, lParam uintptr) uintptr {
	screen := activeDisplay
	if screen != nil && screen.hwnd == hwnd {
		switch id {
		case 0x10: // WM_CLOSE
			screen.quit = true

			return 0
		case 0x0f: // WM_PAINT
			user.NewProc("ValidateRect").Call(hwnd, 0)
			screen.redraw = true

			return 0
		case 0x14: // WM_ERASEBKGND
			return 1
		case 5, 0x02e0: // WM_SIZE, WM_DPICHANGED
			screen.redraw = true
		case 8:
			screen.lost = true
		case 7:
			screen.regained = true
		case 0x215:
			screen.captureLost = true
		case 0x20: // WM_SETCURSOR
			if uint16(lParam) == 1 {
				screen.applyCursor()

				return 1
			}
		}
	}

	ret, _, _ := defWindowProc.Call(hwnd, id, wParam, lParam)
	return ret
}

// CreateIconIndirect copies the bitmaps, so they can be released immediately.
func makeCursor(shape *cursorShape) uintptr {
	width := shape.size.X
	height := shape.size.Y

	header := bitmap(width, height)

	var ptr unsafe.Pointer

	color, _, _ := gdi.NewProc("CreateDIBSection").Call(0, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&ptr)), 0, 0)
	if color == 0 {
		return 0
	}

	defer gdi.NewProc("DeleteObject").Call(color)

	bgra := unsafe.Slice((*byte)(ptr), len(shape.pixels))
	copy(bgra, shape.pixels)

	for offset := 0; offset < len(bgra); offset += 4 {
		if bgra[offset+3] == 0 {
			clear(bgra[offset : offset+4])
		}
	}

	mask, _, _ := gdi.NewProc("CreateBitmap").Call(uintptr(width), uintptr(height), 1, 1, 0)
	if mask == 0 {
		return 0
	}

	defer gdi.NewProc("DeleteObject").Call(mask)

	info := iconInfo{0, uint32(shape.hot.X), uint32(shape.hot.Y), mask, color}

	cursor, _, _ := user.NewProc("CreateIconIndirect").Call(uintptr(unsafe.Pointer(&info)))
	return cursor
}

func nativeRect(rect image.Rectangle) winRect {
	return winRect{int32(rect.Min.X), int32(rect.Min.Y), int32(rect.Max.X), int32(rect.Max.Y)}
}
