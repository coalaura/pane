package main

import (
	"io"
	"strings"
	"testing"
)

type commandCase struct{ args, addr, backend string }

func TestCLI(t *testing.T) {
	cases := []commandCase{
		{"", "127.0.0.1:5900", "embedded"},
		{"host:5901 --crop 3440x1440+0+1080 --ssh example", "host:5901", "embedded"},
		{"--ssh example --crop 3440x1440+0+1080 host:5901", "host:5901", "embedded"},
		{"--ssh example --ssh-config config", "127.0.0.1:5900", "system"},
		{"--ssh example --ssh-config config --ssh-backend embedded", "127.0.0.1:5900", "embedded"},
	}

	for _, tc := range cases {
		var got options

		cmd := newCommand(func(o options) error {
			got = o

			return nil
		})

		err := cmd.Run(t.Context(), strings.Fields("pane "+tc.args))
		if err != nil {
			t.Fatal(err)
		}

		if got.addr != tc.addr || got.backend != tc.backend || got.cursorMode != "software" || got.scale != "contain" {
			t.Errorf("%q: %+v", tc.args, got)
		}

		if strings.Contains(tc.args, "--crop") && (got.crop != "3440x1440+0+1080" || got.sshHost != "example") {
			t.Errorf("lost crop or host: %+v", got)
		}
	}
}

func TestCLIStopsBeforeDial(t *testing.T) {
	inputs := []string{"--help", "host:5900 extra", "--cursor missing", "--scale stretch", "--unknown", "--crop"}

	for _, args := range inputs {
		cmd := newCommand(func(options) error {
			t.Fatal("unexpected start")

			return nil
		})

		cmd.Writer = io.Discard
		cmd.ErrWriter = io.Discard

		err := cmd.Run(t.Context(), strings.Fields("pane "+args))
		if (err == nil) != (args == "--help") {
			t.Errorf("%s: %v", args, err)
		}
	}
}
