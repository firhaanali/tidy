package targets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsInsideHome(t *testing.T) {
	home := "/Users/test"
	names := make(map[string]bool)
	for _, tg := range Defaults(home) {
		if names[tg.Name] {
			t.Errorf("duplicate name %s", tg.Name)
		}
		names[tg.Name] = true
		if !strings.HasPrefix(tg.Path, home+"/") {
			t.Errorf("%s: %s not inside home", tg.Name, tg.Path)
		}
	}
	for _, name := range []string{"xcode-archives", "android-avd"} {
		tg, _ := Find(Defaults(home), name)
		if tg.Cleaner != nil {
			t.Errorf("%s must be report only", name)
		}
	}
}

func TestApply(t *testing.T) {
	home := "/Users/test"
	tests := []struct {
		name    string
		cfg     Config
		wantErr string
		check   func(t *testing.T, list []Target)
	}{
		{
			name: "disable and add report-only target",
			cfg: Config{
				Disable: []string{"gradle"},
				Targets: []ConfigTarget{{Name: "yarn", Path: "~/Library/Caches/Yarn"}},
			},
			check: func(t *testing.T, list []Target) {
				if _, ok := Find(list, "gradle"); ok {
					t.Error("gradle not disabled")
				}
				y, ok := Find(list, "yarn")
				if !ok || y.Path != "/Users/test/Library/Caches/Yarn" || y.Cleaner != nil {
					t.Errorf("yarn = %+v", y)
				}
			},
		},
		{
			name: "clean opt-in",
			cfg:  Config{Targets: []ConfigTarget{{Name: "yarn", Path: "~/Library/Caches/Yarn", Clean: true}}},
			check: func(t *testing.T, list []Target) {
				if y, _ := Find(list, "yarn"); y.Cleaner == nil {
					t.Error("clean = true ignored")
				}
			},
		},
		{name: "unknown disable", cfg: Config{Disable: []string{"nope"}}, wantErr: "tidak dikenal"},
		{name: "duplicate name", cfg: Config{Targets: []ConfigTarget{{Name: "npm", Path: "~/x"}}}, wantErr: "sudah dipakai"},
		{name: "relative path", cfg: Config{Targets: []ConfigTarget{{Name: "x", Path: "Library/x"}}}, wantErr: "absolut"},
		{name: "clean home itself", cfg: Config{Targets: []ConfigTarget{{Name: "x", Path: "~", Clean: true}}}, wantErr: "di dalam"},
		{name: "clean outside home", cfg: Config{Targets: []ConfigTarget{{Name: "x", Path: "/tmp/x", Clean: true}}}, wantErr: "di dalam"},
		{
			name: "report-only outside home is allowed",
			cfg:  Config{Targets: []ConfigTarget{{Name: "x", Path: "/opt/x"}}},
			check: func(t *testing.T, list []Target) {
				if _, ok := Find(list, "x"); !ok {
					t.Error("missing x")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := Apply(Defaults(home), tt.cfg, home)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err=%v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, list)
		})
	}
}

func TestLoad(t *testing.T) {
	home := t.TempDir()
	list, err := Load(home)
	if err != nil || len(list) != len(Defaults(home)) {
		t.Fatalf("missing config: len=%d err=%v", len(list), err)
	}

	path := ConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "disable = [\"npm\"]\n\n[[target]]\nname = \"yarn\"\npath = \"~/Library/Caches/Yarn\"\n"
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err = Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := Find(list, "npm"); ok {
		t.Error("npm not disabled")
	}
	if _, ok := Find(list, "yarn"); !ok {
		t.Error("yarn missing")
	}

	if err := os.WriteFile(path, []byte("disable = ["), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(home); err == nil {
		t.Error("want error for invalid TOML")
	}
}
