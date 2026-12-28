package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestLauncherProfiles(test *testing.T) {
	home := test.TempDir()
	launcher := newLauncher(home)

	if launcher.path != filepath.Join(home, ".config", "pane.yml") || launcher.loadErr != nil {
		test.Fatal(launcher.path, launcher.loadErr)
	}

	entry := defaults()
	entry.Name = "example / work"
	entry.SSH = "example"
	entry.Hybrid = true
	entry.Crop = "3440x1440+0+1080"
	entry.Cursor = "server"
	entry.Full = true
	entry.Invert = true
	entry.Debug = true
	launcher.ssh = true
	launcher.host.SetText(entry.SSH)
	launcher.name.SetText(entry.Name)
	launcher.mode = 2

	values := []string{"3440", "1440", "0", "1080"}

	for index, value := range values {
		launcher.crop[index].SetText(value)
	}

	launcher.cursor = 2
	launcher.hybrid = true
	launcher.full = true
	launcher.invert = true
	launcher.debug = true
	launcher.password.SetText("never-write-this")
	launcher.submit(false)

	if launcher.failure {
		test.Fatal(launcher.status)
	}

	data, err := os.ReadFile(launcher.path)
	if err != nil || strings.Contains(string(data), "never-write-this") {
		test.Fatal("unexpected credential or missing file", err)
	}

	if runtime.GOOS != "windows" {
		fi, err := os.Stat(launcher.path)
		if err != nil || fi.Mode().Perm() != 0600 {
			test.Fatal("permissions", err)
		}
	}

	launcher.edit(defaults())
	launcher.name.SetText("Second")
	launcher.ssh = true
	launcher.host.SetText("user@example")
	launcher.mode = 1
	launcher.backend = 1
	launcher.config.SetText("example folder/ssh.conf")
	launcher.submit(false)

	if launcher.failure {
		test.Fatal(launcher.status)
	}

	launcher = newLauncher(home)
	if launcher.loadErr != nil {
		test.Fatal(launcher.loadErr)
	}

	if len(launcher.cfg.Profiles) != 2 || launcher.cfg.Profiles[0] != entry || launcher.original != "Second" || launcher.mode != 1 || launcher.backend != 1 {
		test.Fatalf("%+v", launcher.cfg)
	}

	got, err := launcher.profile()
	if err != nil || !strings.Contains(got.command(), "'example folder/ssh.conf'") {
		test.Fatal(err, got.command())
	}

	launcher.remove()

	if !launcher.confirm || len(launcher.cfg.Profiles) != 2 {
		test.Fatal("missing confirmation")
	}

	launcher.remove()

	launcher = newLauncher(home)
	got, err = launcher.profile()

	if err != nil || got != entry || len(launcher.cfg.Profiles) != 1 {
		test.Fatal(err, got, launcher.cfg)
	}

	files, _ := os.ReadDir(filepath.Dir(launcher.path))
	if len(files) != 1 {
		test.Fatal(files)
	}
}

func TestProfileCLI(test *testing.T) {
	entry := defaults()
	entry.SSH = "example"
	entry.Cursor = "local"
	entry.Crop = "3440x1440+0+1080"
	entry.Hybrid = true
	entry.Invert = true
	entry.Full = true
	entry.Debug = true

	var got options

	want := options{
		addr:        entry.Address,
		sshHost:     entry.SSH,
		backend:     "embedded",
		cursorMode:  entry.Cursor,
		crop:        entry.Crop,
		scale:       "contain",
		hybrid:      true,
		fullUpdates: true,
		debugCursor: true,
		invert:      true,
	}

	err := newCommand(func(opts options) error {
		got = opts

		return nil
	}).Run(test.Context(), append([]string{"pane"}, entry.args()...))

	if err != nil || !reflect.DeepEqual(got, want) {
		test.Fatal(err, got)
	}

	if entry.validate() != nil {
		test.Fatal("bad profile")
	}

	entry.Crop = "0x1+0+0"
	if entry.validate() == nil {
		test.Fatal("accepted empty crop")
	}
}

func TestBrokenConfigPreserved(test *testing.T) {
	home := test.TempDir()
	path := settingsPath(home)

	os.MkdirAll(filepath.Dir(path), 0700)

	bad := []byte("profiles: [broken")

	err := os.WriteFile(path, bad, 0600)
	if err != nil {
		test.Fatal(err)
	}

	launcher := newLauncher(home)
	if launcher.loadErr == nil {
		test.Fatal("accepted invalid file")
	}

	launcher.submit(false)

	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(bad) {
		test.Fatal("file overwritten")
	}
}

func TestAliasList(test *testing.T) {
	home := test.TempDir()
	dir := filepath.Join(home, ".ssh")

	os.MkdirAll(dir, 0700)

	err := os.WriteFile(filepath.Join(dir, "config"), []byte("Host zeta alpha\n HostName test\nHost *\n User example\n"), 0600)
	if err != nil {
		test.Fatal(err)
	}

	if strings.Join(aliases(home), ",") != "alpha,zeta" {
		test.Fatal(aliases(home))
	}
}
