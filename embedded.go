package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/coalaura/scfg"
	"golang.org/x/crypto/ssh"
)

type tunnel struct {
	net.Conn
	transport *ssh.Client
}

func (forwarder *tunnel) Close() error {
	err := forwarder.Conn.Close()
	forwarder.transport.Close()

	return err
}

func (ui sessionUI) embeddedSSH(home, host, destination string, requireHybrid bool) (net.Conn, error) {
	username, alias, explicit := strings.Cut(host, "@")
	if !explicit {
		alias = host
	}

	if alias == "" || explicit && username == "" {
		return nil, fmt.Errorf("invalid SSH host %q", host)
	}

	resolver, err := scfg.ParseResolver(home)
	if err != nil {
		return nil, err
	}

	server := resolver.Resolve(alias)

	if explicit {
		server.User = username
	}

	if server.ProxyJump != "" && !strings.EqualFold(server.ProxyJump, "none") {
		return nil, errors.New("ProxyJump requires --ssh-backend system")
	}

	verifier, err := scfg.ParseHostKeyVerifier(home)
	if err != nil {
		return nil, err
	}

	addr := server.Addr()
	alg := ssh.SupportedAlgorithms()

	cfg := &ssh.ClientConfig{
		User:         server.DefaultUser(),
		Timeout:      server.Timeout(10 * time.Second),
		KeyExchanges: alg.KeyExchanges,
		Ciphers:      alg.Ciphers,
		MACs:         alg.MACs,
	}

	if requireHybrid {
		cfg.KeyExchanges = []string{ssh.KeyExchangeMLKEM768X25519}
	}

	verifier.ConfigureClient(addr, cfg)
	verify := cfg.HostKeyCallback

	cfg.HostKeyCallback = func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := verify(hostname, remote, key)
		if err != nil {
			return fmt.Errorf("verify %s against ~/.ssh/known_hosts (presented %s %s): %w", hostname, key.Type(), ssh.FingerprintSHA256(key), err)
		}

		return nil
	}

	auth, keyErr := server.AuthMethod(home, nil)

	_, needsPassphrase := errors.AsType[*ssh.PassphraseMissingError](keyErr)
	if needsPassphrase {
		pass, err := ui.secret("SSH key passphrase: ")
		if err != nil {
			return nil, err
		}

		auth, keyErr = server.AuthMethod(home, pass)
		clear(pass)

		if keyErr != nil {
			return nil, keyErr
		}
	}

	cfg.Auth = append(auth, ssh.PasswordCallback(func() (string, error) {
		pass, err := ui.secret("SSH password for " + server.User + "@" + addr + ": ")
		defer clear(pass)

		return string(pass), err
	}))

	raw, err := net.DialTimeout("tcp", addr, cfg.Timeout)
	if err != nil {
		return nil, err
	}

	raw.SetDeadline(time.Now().Add(90 * time.Second))

	conn, chans, requests, err := ssh.NewClientConn(raw, addr, cfg)
	if err != nil {
		raw.Close()

		if keyErr != nil {
			return nil, fmt.Errorf("%w (SSH identities: %v)", err, keyErr)
		}

		return nil, err
	}

	raw.SetDeadline(time.Time{})

	client := ssh.NewClient(conn, chans, requests)

	if meta, ok := conn.(ssh.AlgorithmsConnMetadata); ok {
		algorithms := meta.Algorithms()
		fmt.Fprintf(os.Stderr, "SSH %s  KEX %s  host key %s\n", addr, algorithms.KeyExchange, algorithms.HostKey)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	channel, err := client.DialContext(ctx, "tcp", destination)
	if err != nil {
		client.Close()

		return nil, err
	}

	return bridge(client, channel), nil
}

// net.Pipe supplies the deadlines SSH channels lack.
func bridge(client *ssh.Client, channel net.Conn) net.Conn {
	local, peer := net.Pipe()

	copyStream := func(dst, src net.Conn) {
		io.Copy(dst, src)

		peer.Close()
		client.Close()
	}

	go copyStream(channel, peer)
	go copyStream(peer, channel)

	return &tunnel{Conn: local, transport: client}
}

func embeddedSSH(home, host, destination string, requireHybrid bool) (net.Conn, error) {
	return (sessionUI{secret: readSecret}).embeddedSSH(home, host, destination, requireHybrid)
}
