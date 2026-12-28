package main

import (
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
)

const echoInput = 4

var (
	setConsoleHandler = kernel.NewProc("SetConsoleCtrlHandler")
	passwordHandler   = syscall.NewCallback(handlePasswordInterrupt)
	passwordSignals   atomic.Pointer[chan os.Signal]
)

func readSecret(prompt string) ([]byte, error) {
	handle := syscall.Handle(os.Stdin.Fd())

	var mode uint32

	err := syscall.GetConsoleMode(handle, &mode)
	if err != nil {
		return passwordLine(os.Stdin)
	}

	setMode := kernel.NewProc("SetConsoleMode")

	signals := make(chan os.Signal, 1)
	passwordSignals.Store(&signals)
	defer passwordSignals.Store(nil)

	// Attaching a console resets the handlers installed by the Go runtime.
	ok, _, err := setConsoleHandler.Call(passwordHandler, 1)
	if ok == 0 {
		return nil, err
	}

	defer setConsoleHandler.Call(passwordHandler, 0)

	ok, _, err = setMode.Call(uintptr(handle), uintptr(mode&^echoInput))
	if ok == 0 {
		return nil, err
	}

	defer setMode.Call(uintptr(handle), uintptr(mode))
	defer fmt.Fprintln(os.Stderr)

	return promptPassword(prompt, signals)
}

func handlePasswordInterrupt(event uint32) uintptr {
	signals := passwordSignals.Load()
	if signals == nil || event != syscall.CTRL_C_EVENT && event != syscall.CTRL_BREAK_EVENT {
		return 0
	}

	select {
	case *signals <- os.Interrupt:
	default:
	}

	return 1
}
