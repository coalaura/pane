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
	Last     string    `yaml:"last"`
	Profiles []profile `yaml:"profiles"`
}

type profile struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
	SSH     string `yaml:"ssh,omitempty"`
	Backend string `yaml:"ssh-backend,omitempty"`
	Config  string `yaml:"ssh-config,omitempty"`
	Hybrid  bool   `yaml:"require-hybrid,omitempty"`
	Select  bool   `yaml:"select,omitempty"`
	Crop    string `yaml:"crop,omitempty"`
	Cursor  string `yaml:"cursor"`
	Invert  bool   `yaml:"invert-scroll,omitempty"`
	Full    bool   `yaml:"full-updates,omitempty"`
	Debug   bool   `yaml:"debug-cursor,omitempty"`
	Scale   string `yaml:"scale"`
}

func (s settings) save(path string) error {
	data, err := yaml.Marshal(s)
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)

	err = os.MkdirAll(dir, 0700)
	if err != nil {
		return err
	}

	f, err := os.CreateTemp(dir, ".pane-*")
	if err != nil {
		return err
	}

	defer os.Remove(f.Name())

	_, err = f.Write(data)
	closeErr := f.Close()

	if err != nil {
		return err
	}

	if closeErr != nil {
		return closeErr
	}

	return os.Rename(f.Name(), path)
}

func (s settings) index(name string) int {
	return slices.IndexFunc(s.Profiles, func(p profile) bool {
		return p.Name == name
	})
}

// Keep the current settings intact until the draft is saved.
func (s settings) with(old string, p profile) (settings, error) {
	i := s.index(old)
	j := s.index(p.Name)

	if j >= 0 && j != i {
		return s, fmt.Errorf("a profile named %q already exists", p.Name)
	}

	s.Profiles = slices.Clone(s.Profiles)

	if i < 0 {
		s.Profiles = append(s.Profiles, p)
	} else {
		s.Profiles[i] = p
	}

	s.Last = p.Name

	return s, nil
}

func (p profile) validate() error {
	host, port, err := net.SplitHostPort(p.Address)
	n, e := strconv.Atoi(port)

	if err != nil || host == "" || e != nil || n < 1 || n > 65535 {
		return errors.New("enter an address with a port, e.g. 127.0.0.1:5900")
	}

	if p.SSH != "" && (strings.HasPrefix(p.SSH, "-") || strings.ContainsAny(p.SSH, " \t\r\n")) {
		return errors.New("enter a valid SSH host alias or user@host")
	}

	if p.Config != "" && (p.Backend != "system" || p.SSH == "") {
		return errors.New("a custom SSH config requires system SSH")
	}

	if p.Hybrid && (p.Backend != "embedded" || p.SSH == "") {
		return errors.New("hybrid key exchange requires embedded SSH")
	}

	if p.Crop != "" {
		m := geometry.FindStringSubmatch(p.Crop)
		if m == nil {
			return errors.New("fill in width, height, X and Y")
		}

		var v [4]int

		for i := range v {
			v[i], _ = strconv.Atoi(m[i+1])
		}

		if v[0] == 0 || v[1] == 0 || v[0]+v[2] > 65535 || v[1]+v[3] > 65535 {
			return errors.New("crop dimensions must be positive and fit within 65535 pixels")
		}
	}

	return nil
}

func (p profile) args() []string {
	a := []string{p.Address}

	if p.SSH != "" {
		a = append(a, "--ssh", p.SSH)

		if p.Backend == "system" {
			a = append(a, "--ssh-backend", "system")
		}

		if p.Config != "" {
			a = append(a, "--ssh-config", p.Config)
		}

		if p.Hybrid {
			a = append(a, "--require-hybrid")
		}
	}

	if p.Crop != "" {
		a = append(a, "--crop", p.Crop)
	}

	if p.Select {
		a = append(a, "--select")
	}

	if p.Cursor != "software" {
		a = append(a, "--cursor", p.Cursor)
	}

	if p.Invert {
		a = append(a, "--invert-scroll")
	}

	if p.Full {
		a = append(a, "--full-updates")
	}

	if p.Debug {
		a = append(a, "--debug-cursor")
	}

	return a
}

func (p profile) command() string {
	a := p.args()

	for i, arg := range a {
		if arg != "" && strings.Trim(arg, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.:@/+") == "" {
			continue
		}

		escape := "'\\''"

		if runtime.GOOS == "windows" {
			escape = "''"
		}

		a[i] = "'" + strings.ReplaceAll(arg, "'", escape) + "'"
	}

	return "pane " + strings.Join(a, " ")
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

	var s settings

	err = yaml.UnmarshalWithOptions(data, &s, yaml.Strict())
	if err != nil {
		return settings{}, err
	}

	seen := make(map[string]bool, len(s.Profiles))
	fallback := defaults()

	for i := range s.Profiles {
		p := &s.Profiles[i]
		p.Name = strings.TrimSpace(p.Name)

		if p.Name == "" || seen[p.Name] {
			return settings{}, errors.New("profile names must be nonempty and unique")
		}

		seen[p.Name] = true

		if p.Scale == "" {
			p.Scale = fallback.Scale
		}

		if p.Cursor == "" {
			p.Cursor = fallback.Cursor
		}

		if p.Backend == "" {
			p.Backend = fallback.Backend
		}

		validCursor := slices.Contains([]string{"local", "software", "server"}, p.Cursor)
		validBackend := p.Backend == "embedded" || p.Backend == "system"

		if p.Scale != "contain" || !validCursor || !validBackend {
			return settings{}, fmt.Errorf("unsupported option in profile %q", p.Name)
		}
	}

	return s, nil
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
