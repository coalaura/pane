package main

import (
	"bytes"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type channelDestination struct {
	Host       string
	Port       uint32
	Source     string
	OriginPort uint32
}

func TestEmbeddedTunnel(test *testing.T) {
	hostKey, err := ssh.GenerateCompositeKey(ssh.KeyAlgoMLDSA44Ed25519)
	if err != nil {
		test.Fatal(err)
	}

	host, err := ssh.NewSignerFromKey(hostKey)
	if err != nil {
		test.Fatal(err)
	}

	identity, err := ssh.GenerateCompositeKey(ssh.KeyAlgoMLDSA44Ed25519)
	if err != nil {
		test.Fatal(err)
	}

	signer, err := ssh.NewSignerFromKey(identity)
	if err != nil {
		test.Fatal(err)
	}

	block, err := ssh.MarshalPrivateKey(identity, "test")
	if err != nil {
		test.Fatal(err)
	}

	modes := []string{"hybrid", "untrusted", "classical-only"}

	for _, mode := range modes {
		test.Run(mode, func(test *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				test.Fatal(err)
			}

			defer ln.Close()

			home := test.TempDir()

			dir := filepath.Join(home, ".ssh")

			err = os.Mkdir(dir, 0700)
			if err != nil {
				test.Fatal(err)
			}

			write := func(name string, data []byte) {
				test.Helper()

				err := os.WriteFile(filepath.Join(dir, name), data, 0600)
				if err != nil {
					test.Fatal(err)
				}
			}

			write("id_mldsa44_ed25519", pem.EncodeToMemory(block))
			write("config", fmt.Appendf(nil, "Host fixture\n HostName 127.0.0.1\n User viewer\n Port %d\n", ln.Addr().(*net.TCPAddr).Port))

			if mode != "untrusted" {
				write("known_hosts", []byte(knownhosts.Line([]string{ln.Addr().String()}, host.PublicKey())+"\n"))
			}

			cfg := &ssh.ServerConfig{PublicKeyCallback: func(metadata ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
				if metadata.User() != "viewer" || !bytes.Equal(key.Marshal(), signer.PublicKey().Marshal()) {
					return nil, fmt.Errorf("wrong login")
				}

				return nil, nil
			}}

			cfg.AddHostKey(host)

			if mode == "classical-only" {
				cfg.KeyExchanges = []string{ssh.KeyExchangeCurve25519}
			}

			result := make(chan error, 1)

			go func() {
				result <- serveEcho(ln, cfg)
			}()

			conn, err := embeddedSSH(home, "fixture", "127.0.0.1:5900", true)

			if mode != "hybrid" {
				if err == nil {
					conn.Close()
					test.Fatal("unexpected success")
				}

				if mode == "untrusted" && !strings.Contains(err.Error(), "known_hosts") {
					test.Fatal(err)
				}

				if mode == "classical-only" && !strings.Contains(err.Error(), "key exchange") {
					test.Fatal(err)
				}

				return
			}

			if err != nil {
				test.Fatal(err)
			}

			defer conn.Close()

			err = conn.SetDeadline(time.Now().Add(4 * time.Second))
			if err != nil {
				test.Fatal(err)
			}

			data := []byte("RFB 003.008\n")

			_, err = conn.Write(data)
			if err != nil {
				test.Fatal(err)
			}

			got := make([]byte, len(data))

			_, err = io.ReadFull(conn, got)
			if err != nil || !bytes.Equal(data, got) {
				test.Fatal(err, got)
			}

			conn.Close()

			err = <-result
			if err != nil {
				test.Fatal(err)
			}
		})
	}
}

func serveEcho(ln net.Listener, cfg *ssh.ServerConfig) error {
	raw, err := ln.Accept()
	if err != nil {
		return err
	}

	defer raw.Close()

	raw.SetDeadline(time.Now().Add(8 * time.Second))

	server, channels, requests, err := ssh.NewServerConn(raw, cfg)
	if err != nil {
		return err
	}

	defer server.Close()

	go ssh.DiscardRequests(requests)

	ch := <-channels
	if ch == nil || ch.ChannelType() != "direct-tcpip" {
		return fmt.Errorf("wrong channel")
	}

	var dst channelDestination

	err = ssh.Unmarshal(ch.ExtraData(), &dst)
	if err != nil {
		return err
	}

	if dst.Host != "127.0.0.1" || dst.Port != 5900 {
		return fmt.Errorf("wrong destination %v", dst)
	}

	stream, reqs, err := ch.Accept()
	if err != nil {
		return err
	}

	go ssh.DiscardRequests(reqs)

	_, err = io.Copy(stream, stream)
	return err
}
