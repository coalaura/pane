package main

import (
	"errors"
	"os"
	"syscall"
)

const parentConsole = 0xffffffff

type consoleStream struct {
	file   **os.File
	handle syscall.Handle
	name   string
	mode   int
}

var (
	attachConsole = kernel.NewProc("AttachConsole")
	allocConsole  = kernel.NewProc("AllocConsole")
)

func attachCLIConsole() {
	streams := [...]consoleStream{
		{&os.Stdin, syscall.Stdin, "CONIN$", os.O_RDONLY},
		{&os.Stdout, syscall.Stdout, "CONOUT$", os.O_WRONLY},
		{&os.Stderr, syscall.Stderr, "CONOUT$", os.O_WRONLY},
	}

	var (
		missing      [len(streams)]bool
		needsConsole bool
	)

	for index, stream := range streams {
		_, err := syscall.GetFileType(stream.handle)
		missing[index] = stream.handle == 0 || err != nil
		needsConsole = needsConsole || missing[index]
	}

	if !needsConsole {
		return
	}

	attached, _, err := attachConsole.Call(parentConsole)
	if attached == 0 && !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		allocated, _, _ := allocConsole.Call()
		if allocated == 0 {
			return
		}
	}

	// Keep any inherited pipes or file redirections.
	for index, stream := range streams {
		if !missing[index] {
			continue
		}

		file, err := os.OpenFile(stream.name, stream.mode, 0)
		if err == nil {
			*stream.file = file
		}
	}
}
