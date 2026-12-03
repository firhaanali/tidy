package targets

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/firhaanali/tidy/internal/clean"
)

// Config is ~/.config/tidy/config.toml:
//
//	disable = ["gradle"]
//
//	[[target]]
//	name = "bun"
//	path = "~/.bun/install/cache"
//	clean = true   # opt-in; without it the target is report only
//	impact = "Paket diunduh ulang"
type Config struct {
	Disable []string       `toml:"disable"`
	Targets []ConfigTarget `toml:"target"`
}

type ConfigTarget struct {
	Name   string `toml:"name"`
	Path   string `toml:"path"`
	Clean  bool   `toml:"clean"`
	Impact string `toml:"impact"`
}

func ConfigPath(home string) string {
	return filepath.Join(home, ".config", "tidy", "config.toml")
}

// Load returns the default targets adjusted by the config file under home.
// A missing config file is not an error.
func Load(home string) ([]Target, error) {
	var cfg Config
	path := ConfigPath(home)
	_, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return Defaults(home), nil
	}
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", path, err)
	}
	list, err := Apply(Defaults(home), cfg, home)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return list, nil
}

// Apply removes disabled targets and appends the config's own targets.
// Config targets are report only unless clean = true, and cleanable ones
// must lie strictly inside home.
func Apply(list []Target, cfg Config, home string) ([]Target, error) {
	disabled := make(map[string]bool)
	for _, name := range cfg.Disable {
		if _, ok := Find(list, name); !ok {
			return nil, fmt.Errorf("disable: target %q tidak dikenal", name)
		}
		disabled[name] = true
	}

	var out []Target
	for _, t := range list {
		if !disabled[t.Name] {
			out = append(out, t)
		}
	}

	seen := make(map[string]bool)
	for _, t := range list {
		seen[t.Name] = true
	}
	for _, ct := range cfg.Targets {
		if ct.Name == "" || strings.ContainsAny(ct.Name, `/\~ `) {
			return nil, fmt.Errorf("target: nama %q tidak valid", ct.Name)
		}
		if seen[ct.Name] {
			return nil, fmt.Errorf("target: nama %q sudah dipakai", ct.Name)
		}
		seen[ct.Name] = true

		path := ExpandHome(ct.Path, home)
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("target %q: path harus absolut atau diawali ~/", ct.Name)
		}
		t := Target{Name: ct.Name, Path: filepath.Clean(path), Impact: ct.Impact}
		if ct.Clean {
			rel, err := filepath.Rel(home, t.Path)
			if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
				return nil, fmt.Errorf("target %q: clean = true hanya untuk path di dalam %s", ct.Name, home)
			}
			t.Cleaner = clean.Trash{}
		}
		out = append(out, t)
	}
	return out, nil
}

// ExpandHome replaces a leading "~" or "~/" with home.
func ExpandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}
