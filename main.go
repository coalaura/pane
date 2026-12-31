package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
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
	secret        func(string) ([]byte, error)
	connected     func(image.Point)
	layoutChanged func(*desktopLayout)
	probe         func(*desktopLayout)
	cropChanged   func(string)
}

var version = "dev"

func (ui sessionUI) run(opts options) error {
	conn, err := ui.dialViewer(opts.addr, opts.sshHost, opts.sshConfig, opts.backend, opts.hybrid)
	if err != nil {
		return err
	}

	defer conn.Close()

	server := &client{Conn: conn, wantLayout: ui.layoutChanged != nil || ui.probe != nil, debugCursor: opts.debugCursor, serverCursor: opts.cursorMode == "server"}

	err = conn.SetDeadline(time.Now().Add(90 * time.Second))
	if err != nil {
		return err
	}

	err = server.handshake(func() ([]byte, error) {
		return ui.secret("VNC password: ")
	})

	if err != nil {
		return fmt.Errorf("handshake: %w", err)
	}

	if ui.probe != nil {
		desktop, err := server.detect()
		if err == nil {
			ui.probe(desktop)
		}

		return err
	}

	err = conn.SetDeadline(time.Time{})
	if err != nil {
		return err
	}

	fmt.Printf("Desktop %dx%d\n", server.bounds.Dx(), server.bounds.Dy())

	region, err := parseCrop(opts.crop, server.bounds)
	if err != nil {
		return err
	}

	if opts.debugCursor {
		fmt.Printf("cursor: mode=%s crop=%s full-updates=%t\n", opts.cursorMode, describe(region), opts.fullUpdates)
	}

	view := viewer{
		server:       server,
		ui:           ui,
		localCursor:  opts.cursorMode == "local",
		fullUpdates:  opts.fullUpdates,
		crop:         region,
		selecting:    opts.selectCrop,
		invertScroll: opts.invert,
	}

	return view.run()
}

func passwordLine(reader io.Reader) ([]byte, error) {
	line, _, err := bufio.NewReader(reader).ReadLine()
	return line, err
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
	var opts options

	return &cli.Command{
		Name:        "pane",
		Version:     version,
		Usage:       "View a remote VNC desktop or a cropped region",
		ArgsUsage:   "[host:port]",
		Description: "Run without arguments or with --gui for the connection launcher. The default address is 127.0.0.1:5900. F8 selects a region. Drag, adjust with arrows, Tab switches corners, Enter applies, Esc cancels. F9 fits the current window, F11 toggles fullscreen.",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "ssh",
				Usage:       "SSH host alias or user@host (VNC address is relative to that host)",
				Destination: &opts.sshHost,
			},
			&cli.StringFlag{
				Name:        "ssh-backend",
				Value:       "embedded",
				Usage:       "embedded or system (OpenSSH)",
				Destination: &opts.backend,
			},
			&cli.BoolFlag{
				Name:        "require-hybrid",
				Usage:       "require ML-KEM-768/X25519 SSH key exchange (embedded only)",
				Destination: &opts.hybrid,
			},
			&cli.StringFlag{Name: "ssh-config", Usage: "optional OpenSSH config file (-F)", Destination: &opts.sshConfig},
			&cli.BoolFlag{
				Name:        "full-updates",
				Usage:       "request the entire desktop while retaining the display crop (uses more bandwidth)",
				Destination: &opts.fullUpdates,
			},
			&cli.BoolFlag{
				Name:        "debug-cursor",
				Usage:       "log cursor shapes and local cursor visibility",
				Destination: &opts.debugCursor,
			},
			&cli.StringFlag{
				Name:        "cursor",
				Value:       "software",
				Usage:       "software (draw the remote shape), local (system cursor with remote shape), or server (desktop pixels with a hotspot marker)",
				Destination: &opts.cursorMode,
			},
			&cli.BoolFlag{
				Name:        "invert-scroll",
				Usage:       "reverse wheel direction (restore original viewer behavior)",
				Destination: &opts.invert,
			},
			&cli.StringFlag{Name: "crop", Usage: "WIDTHxHEIGHT+X+Y in combined desktop pixels", Destination: &opts.crop},
			&cli.BoolFlag{
				Name:        "select",
				Usage:       "start in crop selection mode (drag, then Enter)",
				Destination: &opts.selectCrop,
			},
			&cli.StringFlag{
				Name:        "scale",
				Value:       "contain",
				Usage:       "aspect-preserving scale mode (contain)",
				Destination: &opts.scale,
			},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			opts.addr = "127.0.0.1:5900"

			switch cmd.Args().Len() {
			case 0:
			case 1:
				opts.addr = cmd.Args().First()
			default:
				return errors.New("expected at most one host:port")
			}

			if opts.scale != "contain" {
				return errors.New("only --scale contain is supported")
			}

			switch opts.cursorMode {
			case "server", "software", "local":
			default:
				return errors.New("--cursor must be software, local or server")
			}

			if opts.sshConfig != "" && !cmd.IsSet("ssh-backend") {
				opts.backend = "system"
			}

			return start(opts)
		},
	}
}

func run(opts options) error {
	return (sessionUI{secret: readSecret}).run(opts)
}

func main() {
	if len(os.Args) == 1 || len(os.Args) == 2 && os.Args[1] == "--gui" {
		launch()

		return
	}

	attachCLIConsole()
	runtime.LockOSThread()

	err := newCommand(run).Run(context.Background(), os.Args)
	if err != nil && !errors.Is(err, errQuit) {
		fmt.Fprintln(os.Stderr, "pane:", err)
		os.Exit(1)
	}
}
