package main

import (
	"syscall"
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"
)

const (
	darkMode         = 20
	cornerPreference = 33
	captionColor     = 35
	captionTextColor = 36
)

var setWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

func firstWindowEvent(next func() event.Event) event.Event {
	return next()
}

func styleWindow(view app.ViewEvent) {
	win, ok := view.(app.Win32ViewEvent)
	if !ok || win.HWND == 0 {
		return
	}

	styleTitleBar(win.HWND, true)
}

func styleTitleBar(hwnd uintptr, squareCorners bool) {
	if setWindowAttribute.Find() != nil {
		return
	}

	apply := func(attribute uintptr, value uint32) {
		setWindowAttribute.Call(hwnd, attribute, uintptr(unsafe.Pointer(&value)), 4)
	}

	apply(darkMode, 1)
	apply(captionColor, uint32(base.R)|uint32(base.G)<<8|uint32(base.B)<<16)
	apply(captionTextColor, uint32(ink.R)|uint32(ink.G)<<8|uint32(ink.B)<<16)

	if squareCorners {
		apply(cornerPreference, 1)
	}
}
