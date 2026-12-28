package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/coalaura/scfg"
	"github.com/goccy/go-yaml"
)

type settings struct {
	HideGrid bool      `yaml:"hide-grid,omitempty"`
	Last     string    `yaml:"last"`
	Profiles []profile `yaml:"profiles"`
}

type profile struct {
	Desktop *desktopLayout `yaml:"desktop,omitempty"`
	Name    string         `yaml:"name"`
	Address string         `yaml:"address"`
	SSH     string         `yaml:"ssh,omitempty"`
	Backend string         `yaml:"ssh-backend,omitempty"`
	Config  string         `yaml:"ssh-config,omitempty"`
	Hybrid  bool           `yaml:"require-hybrid,omitempty"`
	Select  bool           `yaml:"select,omitempty"`
	Crop    string         `yaml:"crop,omitempty"`
	Cursor  string         `yaml:"cursor"`
	Invert  bool           `yaml:"invert-scroll,omitempty"`
	Full    bool           `yaml:"full-updates,omitempty"`
	Debug   bool           `yaml:"debug-cursor,omitempty"`
	Scale   string         `yaml:"scale"`
}

func (cfg settings) save(path string) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)

	err = os.MkdirAll(dir, 0700)
	if err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, ".pane-*")
	if err != nil {
		return err
	}

	defer os.Remove(file.Name())

	_, err = file.Write(data)
	closeErr := file.Close()

	if err != nil {
		return err
	}

	if closeErr != nil {
		return closeErr
	}

	return os.Rename(file.Name(), path)
}

func (cfg settings) index(name string) int {
	return slices.IndexFunc(cfg.Profiles, func(entry profile) bool {
		return entry.Name == name
	})
}

// Keep the current settings intact until the draft is saved.
func (cfg settings) with(old string, entry profile) (settings, error) {
	index := cfg.index(old)
	duplicateIndex := cfg.index(entry.Name)

	if duplicateIndex >= 0 && duplicateIndex != index {
		return cfg, fmt.Errorf("a profile named %q already exists", entry.Name)
	}

	cfg.Profiles = slices.Clone(cfg.Profiles)

	if index < 0 {
		cfg.Profiles = append(cfg.Profiles, entry)
	} else {
		cfg.Profiles[index] = entry
	}

	cfg.Last = entry.Name

	return cfg, nil
}

func (entry profile) validate() error {
	host, port, err := net.SplitHostPort(entry.Address)
	number, parseErr := strconv.Atoi(port)

	if err != nil || host == "" || parseErr != nil || number < 1 || number > 65535 {
		return errors.New("enter an address with a port, e.g. 127.0.0.1:5900")
	}

	if entry.SSH != "" && (strings.HasPrefix(entry.SSH, "-") || strings.ContainsAny(entry.SSH, " \t\r\n")) {
		return errors.New("enter a valid SSH host alias or user@host")
	}

	if entry.Config != "" && (entry.Backend != "system" || entry.SSH == "") {
		return errors.New("a custom SSH config requires system SSH")
	}

	if entry.Hybrid && (entry.Backend != "embedded" || entry.SSH == "") {
		return errors.New("hybrid key exchange requires embedded SSH")
	}

	if entry.Crop != "" {
		matches := geometry.FindStringSubmatch(entry.Crop)
		if matches == nil {
			return errors.New("fill in width, height, X and Y")
		}

		var coordinates [4]int

		for index := range coordinates {
			coordinates[index], _ = strconv.Atoi(matches[index+1])
		}

		if coordinates[0] == 0 || coordinates[1] == 0 || coordinates[0]+coordinates[2] > 65535 || coordinates[1]+coordinates[3] > 65535 {
			return errors.New("crop dimensions must be positive and fit within 65535 pixels")
		}
	}

	return nil
}

func (entry profile) args() []string {
	args := []string{entry.Address}

	if entry.SSH != "" {
		args = append(args, "--ssh", entry.SSH)

		if entry.Backend == "system" {
			args = append(args, "--ssh-backend", "system")
		}

		if entry.Config != "" {
			args = append(args, "--ssh-config", entry.Config)
		}

		if entry.Hybrid {
			args = append(args, "--require-hybrid")
		}
	}

	if entry.Crop != "" {
		args = append(args, "--crop", entry.Crop)
	}

	if entry.Select {
		args = append(args, "--select")
	}

	if entry.Cursor != "software" {
		args = append(args, "--cursor", entry.Cursor)
	}

	if entry.Invert {
		args = append(args, "--invert-scroll")
	}

	if entry.Full {
		args = append(args, "--full-updates")
	}

	if entry.Debug {
		args = append(args, "--debug-cursor")
	}

	return args
}

func (entry profile) command() string {
	args := entry.args()

	for index, arg := range args {
		if arg != "" && strings.Trim(arg, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.:@/+") == "" {
			continue
		}

		escape := "'\\''"

		if runtime.GOOS == "windows" {
			escape = "''"
		}

		args[index] = "'" + strings.ReplaceAll(arg, "'", escape) + "'"
	}

	return "pane " + strings.Join(args, " ")
}

func defaults() profile {
	return profile{Address: "127.0.0.1:5900", Cursor: "software", Backend: "embedded", Scale: "contain"}
}

func settingsPath(home string) string {
	return filepath.Join(home, ".config", "pane.yml")
}

func loadSettings(path string) (settings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings{}, nil
	}

	if err != nil {
		return settings{}, err
	}

	var cfg settings

	err = yaml.UnmarshalWithOptions(data, &cfg, yaml.Strict())
	if err != nil {
		return settings{}, err
	}

	seen := make(map[string]bool, len(cfg.Profiles))
	fallback := defaults()

	for index := range cfg.Profiles {
		entry := &cfg.Profiles[index]
		entry.Name = strings.TrimSpace(entry.Name)

		if entry.Name == "" || seen[entry.Name] {
			return settings{}, errors.New("profile names must be nonempty and unique")
		}

		seen[entry.Name] = true

		if entry.Scale == "" {
			entry.Scale = fallback.Scale
		}

		if entry.Cursor == "" {
			entry.Cursor = fallback.Cursor
		}

		if entry.Backend == "" {
			entry.Backend = fallback.Backend
		}

		validCursor := slices.Contains([]string{"local", "software", "server"}, entry.Cursor)
		validBackend := entry.Backend == "embedded" || entry.Backend == "system"

		if entry.Scale != "contain" || !validCursor || !validBackend {
			return settings{}, fmt.Errorf("unsupported option in profile %q", entry.Name)
		}
	}

	return cfg, nil
}

func aliases(home string) []string {
	hosts, _ := scfg.ParseConfig(home)
	names := make([]string, 0, len(hosts))

	for name := range hosts {
		names = append(names, name)
	}

	slices.Sort(names)

	return names
}
