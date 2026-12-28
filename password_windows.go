package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

const echoInput = 4

func readSecret(prompt string) ([]byte, error) {
	handle := syscall.Handle(os.Stdin.Fd())

	var mode uint32

	err := syscall.GetConsoleMode(handle, &mode)
	if err != nil {
		return passwordLine(os.Stdin)
	}

	setMode := kernel.NewProc("SetConsoleMode")

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)

	ok, _, err := setMode.Call(uintptr(handle), uintptr(mode&^echoInput))
	if ok == 0 {
		return nil, err
	}

	defer setMode.Call(uintptr(handle), uintptr(mode))
	defer fmt.Fprintln(os.Stderr)

	return promptPassword(prompt, signals)
}
