package clean

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckPath(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	cache := filepath.Join(home, "Library", "Caches", "x")
	must(t, os.MkdirAll(cache, 0o755))
	must(t, os.Symlink(outside, filepath.Join(home, "evil")))
	must(t, os.MkdirAll(filepath.Join(home, "real"), 0o755))
	must(t, os.Symlink(filepath.Join(home, "real"), filepath.Join(home, "alias")))

	tests := []struct {
		name string
		path string
		ok   bool
	}{
		{"cache inside home", cache, true},
		{"home itself", home, false},
		{"home with trailing slash", home + "/", false},
		{"outside home", outside, false},
		{"parent of home", filepath.Dir(home), false},
		{"dotdot escape", filepath.Join(home, "..", filepath.Base(outside)), false},
		{"symlink pointing outside", filepath.Join(home, "evil"), false},
		{"symlink pointing inside", filepath.Join(home, "alias"), false},
		{"relative path", "Library/Caches", false},
		{"missing path", filepath.Join(home, "missing"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckPath(tt.path, home)
			if tt.ok && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if !tt.ok && !errors.Is(err, ErrUnsafePath) {
				t.Errorf("err=%v, want ErrUnsafePath", err)
			}
		})
	}
}

func recordTrash(gotName *string, gotArgs *[]string) Trash {
	return Trash{Run: func(_ context.Context, _, name string, args ...string) error {
		*gotName, *gotArgs = name, args
		return nil
	}}
}

func TestTrashUsesSystemTrashTool(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "trash")
	must(t, os.WriteFile(bin, nil, 0o755))
	old := trashBin
	trashBin = bin
	t.Cleanup(func() { trashBin = old })

	var gotName string
	var gotArgs []string
	path := "/Users/x/-weird name"
	must(t, recordTrash(&gotName, &gotArgs).Clean(context.Background(), path))
	if gotName != bin || len(gotArgs) != 2 || gotArgs[0] != "-s" || gotArgs[1] != path {
		t.Errorf("got %s %v", gotName, gotArgs)
	}
}

func TestTrashFallsBackToFinder(t *testing.T) {
	old := trashBin
	trashBin = filepath.Join(t.TempDir(), "missing")
	t.Cleanup(func() { trashBin = old })

	var gotName string
	var gotArgs []string
	path := `/Users/x/weird "name"; do shell script "rm -rf ~"`
	must(t, recordTrash(&gotName, &gotArgs).Clean(context.Background(), path))
	if gotName != "osascript" || gotArgs[len(gotArgs)-1] != path {
		t.Errorf("got %s %v", gotName, gotArgs)
	}
	for _, a := range gotArgs[:len(gotArgs)-1] {
		if a == path {
			t.Error("path leaked into script")
		}
	}
}

func TestTrashRealMovesFolder(t *testing.T) {
	if _, err := os.Stat(trashBin); err != nil {
		t.Skip("system trash tool not available")
	}
	if os.Getenv("TIDY_TEST_REAL_TRASH") == "" {
		t.Skip("set TIDY_TEST_REAL_TRASH=1 to move a temp folder to the real Trash")
	}
	dir := filepath.Join(t.TempDir(), "tidy-trash-test")
	must(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))
	must(t, (Trash{}).Clean(context.Background(), dir))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("folder still exists after trash: %v", err)
	}
}

func TestCommandNotInstalled(t *testing.T) {
	c := Command{Bins: []string{"tidy-no-such-binary-1", "tidy-no-such-binary-2"}, Args: []string{"x"}}
	if err := c.Clean(context.Background(), ""); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("err=%v, want ErrNotInstalled", err)
	}
}

func TestCommandUsesFirstAvailableBin(t *testing.T) {
	var got string
	c := Command{
		Bins: []string{"tidy-no-such-binary", "true"},
		Args: []string{"a"},
		Run: func(_ context.Context, _, name string, _ ...string) error {
			got = name
			return nil
		},
	}
	must(t, c.Clean(context.Background(), ""))
	if got != "true" {
		t.Errorf("ran %q, want true", got)
	}
}

func TestCommandRunsInEmptyTempDir(t *testing.T) {
	cwd, _ := os.Getwd()
	var dir string
	var entries []os.DirEntry
	c := Command{
		Bins: []string{"true"},
		Run: func(_ context.Context, d, _ string, _ ...string) error {
			dir = d
			entries, _ = os.ReadDir(d)
			return nil
		},
	}
	must(t, c.Clean(context.Background(), ""))
	if dir == "" || dir == cwd || len(entries) != 0 {
		t.Errorf("dir=%q cwd=%q entries=%d, want fresh empty dir", dir, cwd, len(entries))
	}
	cache, _ := os.UserCacheDir()
	parent := filepath.Join(cache, "tidyup")
	if filepath.Dir(dir) != parent {
		t.Errorf("dir=%q, want under %s", dir, parent)
	}
	if fi, err := os.Stat(parent); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("parent mode = %v, err=%v, want 0700", fi.Mode().Perm(), err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("temp dir not removed")
	}
}

func TestCommandRealRun(t *testing.T) {
	if err := (Command{Bins: []string{"true"}}).Clean(context.Background(), ""); err != nil {
		t.Error(err)
	}
	if err := (Command{Bins: []string{"false"}}).Clean(context.Background(), ""); err == nil {
		t.Error("want error from false")
	}
}

func TestRunning(t *testing.T) {
	cmd := exec.Command("sleep", "31.4159")
	must(t, cmd.Start())
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })

	tests := []struct {
		proc Proc
		want bool
	}{
		{Proc{Pattern: "sleep"}, true},
		{Proc{Pattern: "slee"}, false}, // -x matches the exact name only
		{Proc{Pattern: "sleep 31.4159", FullCmd: true}, true},
		{Proc{Pattern: "tidy-no-such-process"}, false},
	}
	for _, tt := range tests {
		if got := Running(tt.proc); got != tt.want {
			t.Errorf("Running(%+v) = %v, want %v", tt.proc, got, tt.want)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
