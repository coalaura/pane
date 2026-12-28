package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestLauncherProfiles(t *testing.T) {
	home := t.TempDir()
	u := newLauncher(home)

	if u.path != filepath.Join(home, ".config", "pane.yml") || u.loadErr != nil {
		t.Fatal(u.path, u.loadErr)
	}

	p := defaults()
	p.Name = "example / work"
	p.SSH = "example"
	p.Hybrid = true
	p.Crop = "3440x1440+0+1080"
	p.Cursor = "server"
	p.Full = true
	p.Invert = true
	p.Debug = true
	u.ssh = true
	u.host.SetText(p.SSH)
	u.name.SetText(p.Name)
	u.mode = 2

	values := []string{"3440", "1440", "0", "1080"}

	for i, s := range values {
		u.crop[i].SetText(s)
	}

	u.cursor = 2
	u.hybrid = true
	u.full = true
	u.invert = true
	u.debug = true
	u.password.SetText("never-write-this")
	u.submit(false)

	if u.failure {
		t.Fatal(u.status)
	}

	data, err := os.ReadFile(u.path)
	if err != nil || strings.Contains(string(data), "never-write-this") {
		t.Fatal("unexpected credential or missing file", err)
	}

	if runtime.GOOS != "windows" {
		fi, err := os.Stat(u.path)
		if err != nil || fi.Mode().Perm() != 0600 {
			t.Fatal("permissions", err)
		}
	}

	u.edit(defaults())
	u.name.SetText("Second")
	u.ssh = true
	u.host.SetText("user@example")
	u.mode = 1
	u.backend = 1
	u.config.SetText("example folder/ssh.conf")
	u.submit(false)

	if u.failure {
		t.Fatal(u.status)
	}

	u = newLauncher(home)
	if u.loadErr != nil {
		t.Fatal(u.loadErr)
	}

	if len(u.cfg.Profiles) != 2 || u.cfg.Profiles[0] != p || u.original != "Second" || u.mode != 1 || u.backend != 1 {
		t.Fatalf("%+v", u.cfg)
	}

	got, err := u.profile()
	if err != nil || !strings.Contains(got.command(), "'example folder/ssh.conf'") {
		t.Fatal(err, got.command())
	}

	u.remove()

	if !u.confirm || len(u.cfg.Profiles) != 2 {
		t.Fatal("missing confirmation")
	}

	u.remove()

	u = newLauncher(home)
	got, err = u.profile()

	if err != nil || got != p || len(u.cfg.Profiles) != 1 {
		t.Fatal(err, got, u.cfg)
	}

	files, _ := os.ReadDir(filepath.Dir(u.path))
	if len(files) != 1 {
		t.Fatal(files)
	}
}

func TestProfileCLI(t *testing.T) {
	p := defaults()
	p.SSH = "example"
	p.Cursor = "local"
	p.Crop = "3440x1440+0+1080"
	p.Hybrid = true
	p.Invert = true
	p.Full = true
	p.Debug = true

	var got options

	want := options{
		addr:        p.Address,
		sshHost:     p.SSH,
		backend:     "embedded",
		cursorMode:  p.Cursor,
		crop:        p.Crop,
		scale:       "contain",
		hybrid:      true,
		fullUpdates: true,
		debugCursor: true,
		invert:      true,
	}

	err := newCommand(func(o options) error {
		got = o

		return nil
	}).Run(t.Context(), append([]string{"pane"}, p.args()...))

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(err, got)
	}

	if p.validate() != nil {
		t.Fatal("bad profile")
	}

	p.Crop = "0x1+0+0"
	if p.validate() == nil {
		t.Fatal("accepted empty crop")
	}
}

func TestBrokenConfigPreserved(t *testing.T) {
	home := t.TempDir()
	path := settingsPath(home)

	os.MkdirAll(filepath.Dir(path), 0700)

	bad := []byte("profiles: [broken")

	err := os.WriteFile(path, bad, 0600)
	if err != nil {
		t.Fatal(err)
	}

	u := newLauncher(home)
	if u.loadErr == nil {
		t.Fatal("accepted invalid file")
	}

	u.submit(false)

	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(bad) {
		t.Fatal("file overwritten")
	}
}

func TestAliasList(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh")

	os.MkdirAll(dir, 0700)

	err := os.WriteFile(filepath.Join(dir, "config"), []byte("Host zeta alpha\n HostName test\nHost *\n User example\n"), 0600)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(aliases(home), ",") != "alpha,zeta" {
		t.Fatal(aliases(home))
	}
}
