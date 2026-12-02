// Package targets lists the known cache locations tidyup may scan and clean.
package targets

import (
	"path/filepath"

	"github.com/firhaanali/tidy/internal/clean"
)

// Target is one known cache location.
type Target struct {
	Name    string
	Path    string
	Cleaner clean.Cleaner // nil means report only, never deleted
	Impact  string
}

// Defaults returns the built-in v1 targets under home.
func Defaults(home string) []Target {
	p := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	trash := clean.Trash{}
	cmd := func(bins []string, args ...string) clean.Command { return clean.Command{Bins: bins, Args: args} }

	return []Target{
		{"xcode-derived", p("Library", "Developer", "Xcode", "DerivedData"), trash, "Build Xcode berikutnya lebih lama"},
		{"xcode-device-support", p("Library", "Developer", "Xcode", "iOS DeviceSupport"), trash, "Dibuat ulang saat iPhone dicolok"},
		{"xcode-archives", p("Library", "Developer", "Xcode", "Archives"), nil, "Berisi build rilis; tidak dihapus otomatis"},
		{"simulators", p("Library", "Developer", "CoreSimulator"), cmd([]string{"xcrun"}, "simctl", "delete", "unavailable"), "Hanya simulator yang tidak terpakai"},
		{"gradle", p(".gradle", "caches"), trash, "Dependensi diunduh ulang"},
		{"android-avd", p(".android", "avd"), nil, "Emulator berisi data"},
		{"npm", p(".npm", "_cacache"), cmd([]string{"npm"}, "cache", "clean", "--force"), "Paket diunduh ulang"},
		{"pip", p("Library", "Caches", "pip"), cmd([]string{"pip3", "pip"}, "cache", "purge"), "Paket diunduh ulang"},
		{"homebrew", p("Library", "Caches", "Homebrew"), cmd([]string{"brew"}, "cleanup", "--prune=all"), "Bottle lama hilang; juga menghapus versi lama formula di Cellar"},
		{"cocoapods", p("Library", "Caches", "CocoaPods"), cmd([]string{"pod"}, "cache", "clean", "--all"), "Pod diunduh ulang"},
		{"go-build", p("Library", "Caches", "go-build"), cmd([]string{"go"}, "clean", "-cache"), "Build Go berikutnya lebih lama"},
	}
}

// Find returns the target with the given name.
func Find(list []Target, name string) (Target, bool) {
	for _, t := range list {
		if t.Name == name {
			return t, true
		}
	}
	return Target{}, false
}
