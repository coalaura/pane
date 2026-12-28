package main

import (
	"syscall"
	"unsafe"

	"gioui.org/app"
)

const (
	darkMode         = 20
	cornerPreference = 33
	captionColor     = 35
)

func styleWindow(view app.ViewEvent) {
	win, ok := view.(app.Win32ViewEvent)
	if !ok || win.HWND == 0 {
		return
	}

	set := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if set.Find() != nil {
		return
	}

	apply := func(attribute uintptr, value uint32) {
		set.Call(win.HWND, attribute, uintptr(unsafe.Pointer(&value)), 4)
	}

	apply(darkMode, 1)
	apply(cornerPreference, 1)
	apply(captionColor, uint32(rail.R)|uint32(rail.G)<<8|uint32(rail.B)<<16)
}
