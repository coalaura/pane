package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
)

// net.Pipe adds RFB deadlines to the OpenSSH pipes.
func startSSH(cmd *exec.Cmd) (net.Conn, error) {
	stdin, toSSH, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	defer stdin.Close()

	fromSSH, stdout, err := os.Pipe()
	if err != nil {
		toSSH.Close()

		return nil, err
	}

	defer stdout.Close()

	cmd.Stdin = stdin
	cmd.Stdout = stdout

	err = cmd.Start()
	if err != nil {
		toSSH.Close()
		fromSSH.Close()

		return nil, fmt.Errorf("start Windows OpenSSH: %w", err)
	}

	conn, peer := net.Pipe()

	go func() {
		defer toSSH.Close()
		defer peer.Close()

		io.Copy(toSSH, peer)
	}()

	go func() {
		defer fromSSH.Close()
		defer peer.Close()

		io.Copy(peer, fromSSH)
	}()

	return conn, nil
}
