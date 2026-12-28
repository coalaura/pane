package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/urfave/cli/v3"
)

type passwordResult struct {
	password []byte
	err      error
}

type options struct {
	addr, sshHost, backend, sshConfig, cursorMode, crop, scale string
	hybrid, fullUpdates, debugCursor, invert, selectCrop       bool
}

type sessionUI struct {
	secret      func(string) ([]byte, error)
	connected   func()
	cropChanged func(string)
}

func (ui sessionUI) run(o options) error {
	conn, err := ui.dialViewer(o.addr, o.sshHost, o.sshConfig, o.backend, o.hybrid)
	if err != nil {
		return err
	}

	defer conn.Close()

	c := &client{Conn: conn, debugCursor: o.debugCursor, serverCursor: o.cursorMode == "server"}

	err = conn.SetDeadline(time.Now().Add(90 * time.Second))
	if err != nil {
		return err
	}

	err = c.handshake(func() ([]byte, error) {
		return ui.secret("VNC password: ")
	})

	if err != nil {
		return fmt.Errorf("handshake: %w", err)
	}

	err = conn.SetDeadline(time.Time{})
	if err != nil {
		return err
	}

	fmt.Printf("Desktop %dx%d\n", c.bounds.Dx(), c.bounds.Dy())

	r, err := parseCrop(o.crop, c.bounds)
	if err != nil {
		return err
	}

	if o.debugCursor {
		fmt.Printf("cursor: mode=%s crop=%s full-updates=%t\n", o.cursorMode, describe(r), o.fullUpdates)
	}

	v := viewer{
		c:            c,
		ui:           ui,
		localCursor:  o.cursorMode == "local",
		fullUpdates:  o.fullUpdates,
		crop:         r,
		selecting:    o.selectCrop,
		invertScroll: o.invert,
	}

	return v.run()
}

func passwordLine(r io.Reader) ([]byte, error) {
	b, _, err := bufio.NewReader(r).ReadLine()
	return b, err
}

func promptPassword(prompt string, signals <-chan os.Signal) ([]byte, error) {
	fmt.Fprint(os.Stderr, prompt)

	done := make(chan passwordResult, 1)

	go func() {
		password, err := passwordLine(os.Stdin)
		done <- passwordResult{password: password, err: err}
	}()

	select {
	case <-signals:
		return nil, errors.New("cancelled")
	case result := <-done:
		return result.password, result.err
	}
}

func newCommand(start func(options) error) *cli.Command {
	var o options

	return &cli.Command{
		Name:        "pane",
		Usage:       "View a remote VNC desktop or a cropped region",
		ArgsUsage:   "[host:port]",
		Description: "Run without arguments or with --gui for the connection launcher. The default address is 127.0.0.1:5900. F8 selects a region. Drag, adjust with arrows, Tab switches corners, Enter applies, Esc cancels. F9 fits the current window, F11 toggles fullscreen.",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "ssh",
				Usage:       "SSH host alias or user@host (VNC address is relative to that host)",
				Destination: &o.sshHost,
			},
			&cli.StringFlag{
				Name:        "ssh-backend",
				Value:       "embedded",
				Usage:       "embedded or system (OpenSSH)",
				Destination: &o.backend,
			},
			&cli.BoolFlag{
				Name:        "require-hybrid",
				Usage:       "require ML-KEM-768/X25519 SSH key exchange (embedded only)",
				Destination: &o.hybrid,
			},
			&cli.StringFlag{Name: "ssh-config", Usage: "optional OpenSSH config file (-F)", Destination: &o.sshConfig},
			&cli.BoolFlag{
				Name:        "full-updates",
				Usage:       "request the entire desktop while retaining the display crop (uses more bandwidth)",
				Destination: &o.fullUpdates,
			},
			&cli.BoolFlag{
				Name:        "debug-cursor",
				Usage:       "log cursor shapes and local cursor visibility",
				Destination: &o.debugCursor,
			},
			&cli.StringFlag{
				Name:        "cursor",
				Value:       "software",
				Usage:       "software (remote shape with local fallback), local (system pointer), or server (desktop pixels)",
				Destination: &o.cursorMode,
			},
			&cli.BoolFlag{
				Name:        "invert-scroll",
				Usage:       "reverse wheel direction (restore original viewer behavior)",
				Destination: &o.invert,
			},
			&cli.StringFlag{Name: "crop", Usage: "WIDTHxHEIGHT+X+Y in combined desktop pixels", Destination: &o.crop},
			&cli.BoolFlag{
				Name:        "select",
				Usage:       "start in crop selection mode (drag, then Enter)",
				Destination: &o.selectCrop,
			},
			&cli.StringFlag{
				Name:        "scale",
				Value:       "contain",
				Usage:       "aspect-preserving scale mode (contain)",
				Destination: &o.scale,
			},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			o.addr = "127.0.0.1:5900"

			switch cmd.Args().Len() {
			case 0:
			case 1:
				o.addr = cmd.Args().First()
			default:
				return errors.New("expected at most one host:port")
			}

			if o.scale != "contain" {
				return errors.New("only --scale contain is supported")
			}

			switch o.cursorMode {
			case "server", "software", "local":
			default:
				return errors.New("--cursor must be software, local or server")
			}

			if o.sshConfig != "" && !cmd.IsSet("ssh-backend") {
				o.backend = "system"
			}

			return start(o)
		},
	}
}

func run(o options) error {
	return (sessionUI{secret: readSecret}).run(o)
}

func main() {
	if len(os.Args) == 1 || len(os.Args) == 2 && os.Args[1] == "--gui" {
		launch()

		return
	}

	runtime.LockOSThread()

	err := newCommand(run).Run(context.Background(), os.Args)
	if err != nil && !errors.Is(err, errQuit) {
		fmt.Fprintln(os.Stderr, "pane:", err)
		os.Exit(1)
	}
}
