package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type sshConn struct {
	net.Conn
	process *os.Process
	done    <-chan struct{}
	once    sync.Once
}

func (ui sessionUI) dialViewer(addr, host, config, backend string, hybrid bool) (net.Conn, error) {
	if backend != "embedded" && backend != "system" {
		return nil, fmt.Errorf("unknown SSH backend %q", backend)
	}

	if hybrid && (backend != "embedded" || host == "") {
		return nil, fmt.Errorf("--require-hybrid requires --ssh and the embedded backend")
	}

	if host == "" {
		if config != "" {
			return nil, fmt.Errorf("--ssh-config requires --ssh")
		}

		return net.DialTimeout("tcp", addr, 8*time.Second)
	}

	if strings.HasPrefix(host, "-") || strings.ContainsAny(host, " \t\r\n") {
		return nil, fmt.Errorf("invalid SSH host %q", host)
	}

	_, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}

	if backend == "embedded" {
		if config != "" {
			return nil, fmt.Errorf("--ssh-config requires --ssh-backend system")
		}

		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}

		return ui.embeddedSSH(home, host, addr, hybrid)
	}

	args := []string{}

	if config != "" {
		args = append(args, "-F", config)
	}

	args = append(args, "-o", "ClearAllForwardings=yes", "-T", "-W", addr, "--", host)

	cmd := exec.Command("ssh", args...)
	cmd.Stderr = os.Stderr

	conn, err := startSSH(cmd)
	if err != nil {
		return nil, err
	}

	done := make(chan struct{})

	go func() {
		cmd.Wait()
		close(done)
	}()

	return &sshConn{Conn: conn, process: cmd.Process, done: done}, nil
}

func (conn *sshConn) Close() error {
	err := conn.Conn.Close()

	conn.once.Do(func() {
		select {
		case <-conn.done:
		case <-time.After(500 * time.Millisecond):
			conn.process.Kill()
			<-conn.done
		}
	})

	return err
}

func dialViewer(addr, host, config, backend string, hybrid bool) (net.Conn, error) {
	return (sessionUI{secret: readSecret}).dialViewer(addr, host, config, backend, hybrid)
}
