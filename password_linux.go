package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"unsafe"
)

func readSecret(prompt string) ([]byte, error) {
	fd := os.Stdin.Fd()

	ioctl := func(op uintptr, settings *syscall.Termios) syscall.Errno {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, op, uintptr(unsafe.Pointer(settings)))
		return errno
	}

	var original syscall.Termios

	errno := ioctl(syscall.TCGETS, &original)
	if errno == syscall.ENOTTY {
		return passwordLine(os.Stdin)
	}

	if errno != 0 {
		return nil, errno
	}

	hidden := original
	hidden.Lflag &^= syscall.ECHO

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	errno = ioctl(syscall.TCSETS, &hidden)
	if errno != 0 {
		return nil, errno
	}

	defer func() {
		ioctl(syscall.TCSETS, &original)
		fmt.Fprintln(os.Stderr)
	}()

	return promptPassword(prompt, signals)
}
