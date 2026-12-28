package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"
)

func startSSH(cmd *exec.Cmd) (net.Conn, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}

	parent := os.NewFile(uintptr(fds[0]), "viewer")
	defer parent.Close()

	child := os.NewFile(uintptr(fds[1]), "ssh")
	defer child.Close()

	conn, err := net.FileConn(parent)
	if err != nil {
		return nil, err
	}

	cmd.Stdin = child
	cmd.Stdout = child

	err = cmd.Start()
	if err != nil {
		conn.Close()

		return nil, fmt.Errorf("start ssh: %w", err)
	}

	return conn, nil
}
