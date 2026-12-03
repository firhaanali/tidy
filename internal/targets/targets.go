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
	InUse   []clean.Proc // programs that should be closed before cleaning
}

// Defaults returns the built-in v1 targets under home.
func Defaults(home string) []Target {
	p := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	trash := clean.Trash{}
	cmd := func(bins []string, args ...string) clean.Command { return clean.Command{Bins: bins, Args: args} }

	xcode := []clean.Proc{{Label: "Xcode", Pattern: "Xcode"}}
	gradleUsers := []clean.Proc{
		{Label: "Gradle daemon", Pattern: "GradleDaemon", FullCmd: true},
		{Label: "Android Studio", Pattern: "studio"},
	}

	return []Target{
		{Name: "xcode-derived", Path: p("Library", "Developer", "Xcode", "DerivedData"), Cleaner: trash, Impact: "Build Xcode berikutnya lebih lama", InUse: xcode},
		{Name: "xcode-device-support", Path: p("Library", "Developer", "Xcode", "iOS DeviceSupport"), Cleaner: trash, Impact: "Dibuat ulang saat iPhone dicolok", InUse: xcode},
		{Name: "xcode-archives", Path: p("Library", "Developer", "Xcode", "Archives"), Impact: "Berisi build rilis; tidak dihapus otomatis"},
		{Name: "simulators", Path: p("Library", "Developer", "CoreSimulator"), Cleaner: cmd([]string{"xcrun"}, "simctl", "delete", "unavailable"), Impact: "Hanya simulator yang tidak terpakai", InUse: []clean.Proc{{Label: "Simulator", Pattern: "Simulator"}}},
		{Name: "gradle", Path: p(".gradle", "caches"), Cleaner: trash, Impact: "Dependensi diunduh ulang", InUse: gradleUsers},
		{Name: "android-avd", Path: p(".android", "avd"), Impact: "Emulator berisi data"},
		{Name: "npm", Path: p(".npm", "_cacache"), Cleaner: cmd([]string{"npm"}, "cache", "clean", "--force"), Impact: "Paket diunduh ulang"},
		{Name: "pip", Path: p("Library", "Caches", "pip"), Cleaner: cmd([]string{"pip3", "pip"}, "cache", "purge"), Impact: "Paket diunduh ulang"},
		{Name: "homebrew", Path: p("Library", "Caches", "Homebrew"), Cleaner: cmd([]string{"brew"}, "cleanup", "--prune=all"), Impact: "Bottle lama hilang; juga menghapus versi lama formula di Cellar"},
		{Name: "cocoapods", Path: p("Library", "Caches", "CocoaPods"), Cleaner: cmd([]string{"pod"}, "cache", "clean", "--all"), Impact: "Pod diunduh ulang"},
		{Name: "go-build", Path: p("Library", "Caches", "go-build"), Cleaner: cmd([]string{"go"}, "clean", "-cache"), Impact: "Build Go berikutnya lebih lama"},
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
