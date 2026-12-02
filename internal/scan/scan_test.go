package scan

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

// duBytes returns `du -sk` of path in bytes, the acceptance reference.
func duBytes(t *testing.T, path string) int64 {
	t.Helper()
	out, err := exec.Command("du", "-sk", path).Output()
	if err != nil {
		t.Fatalf("du: %v", err)
	}
	kb, err := strconv.ParseInt(strings.Fields(string(out))[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return kb * 1024
}

type walkFunc func(t *testing.T, root string) Result

var walkers = map[string]walkFunc{
	"seq": func(t *testing.T, root string) Result { return WalkSeq(root, NewInodes()) },
	"parallel": func(t *testing.T, root string) Result {
		return NewWalker(4, nil).Walk(context.Background(), root)
	},
}

func TestWalk(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, root string)
		check func(t *testing.T, root string, r Result)
	}{
		{
			name: "matches du for regular tree",
			setup: func(t *testing.T, root string) {
				writeFile(t, filepath.Join(root, "a.bin"), 1<<20)
				writeFile(t, filepath.Join(root, "sub", "b.bin"), 300_000)
				writeFile(t, filepath.Join(root, "sub", "deep", "c.txt"), 10)
			},
			check: func(t *testing.T, root string, r Result) {
				if r.Files != 3 || r.Dirs != 3 {
					t.Errorf("files=%d dirs=%d, want 3 and 3", r.Files, r.Dirs)
				}
				if want := duBytes(t, root); r.Size != want {
					t.Errorf("size=%d, du=%d", r.Size, want)
				}
			},
		},
		{
			name: "hard link counted once",
			setup: func(t *testing.T, root string) {
				writeFile(t, filepath.Join(root, "a.bin"), 1<<20)
				if err := os.Link(filepath.Join(root, "a.bin"), filepath.Join(root, "b.bin")); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, root string, r Result) {
				if r.Size >= 2<<20 {
					t.Errorf("size=%d counts hard link twice", r.Size)
				}
				if want := duBytes(t, root); r.Size != want {
					t.Errorf("size=%d, du=%d", r.Size, want)
				}
			},
		},
		{
			name: "symlinks are not followed",
			setup: func(t *testing.T, root string) {
				outside := t.TempDir()
				writeFile(t, filepath.Join(outside, "big.bin"), 4<<20)
				must(t, os.Symlink(outside, filepath.Join(root, "link-dir")))
				must(t, os.Symlink(filepath.Join(outside, "big.bin"), filepath.Join(root, "link-file")))
				must(t, os.Symlink(root, filepath.Join(root, "loop")))
			},
			check: func(t *testing.T, root string, r Result) {
				if r.Size >= 4<<20 {
					t.Errorf("size=%d followed a symlink", r.Size)
				}
			},
		},
		{
			name: "sparse file counts allocated blocks",
			setup: func(t *testing.T, root string) {
				f, err := os.Create(filepath.Join(root, "sparse"))
				must(t, err)
				must(t, f.Truncate(100<<20))
				must(t, f.Close())
			},
			check: func(t *testing.T, root string, r Result) {
				if r.Size >= 100<<20 {
					t.Errorf("size=%d uses logical size", r.Size)
				}
			},
		},
		{
			name: "unreadable directory is reported",
			setup: func(t *testing.T, root string) {
				if os.Geteuid() == 0 {
					t.Skip("root can read everything")
				}
				locked := filepath.Join(root, "locked")
				writeFile(t, filepath.Join(locked, "secret"), 100)
				must(t, os.Chmod(locked, 0o000))
				t.Cleanup(func() { os.Chmod(locked, 0o755) })
			},
			check: func(t *testing.T, root string, r Result) {
				want := filepath.Join(root, "locked")
				if len(r.Unreadable) != 1 || r.Unreadable[0] != want {
					t.Errorf("unreadable=%v, want [%s]", r.Unreadable, want)
				}
				if r.RootUnreadable {
					t.Error("root marked unreadable")
				}
			},
		},
	}

	for _, tt := range tests {
		for wname, walk := range walkers {
			t.Run(tt.name+"/"+wname, func(t *testing.T) {
				root := t.TempDir()
				tt.setup(t, root)
				r := walk(t, root)
				if !r.Exists || !r.IsDir || r.Partial {
					t.Fatalf("exists=%v isDir=%v partial=%v", r.Exists, r.IsDir, r.Partial)
				}
				tt.check(t, root, r)
			})
		}
	}
}

func TestWalkMissingRoot(t *testing.T) {
	for wname, walk := range walkers {
		t.Run(wname, func(t *testing.T) {
			r := walk(t, filepath.Join(t.TempDir(), "nope"))
			if r.Exists || r.Size != 0 {
				t.Errorf("got %+v, want missing", r)
			}
		})
	}
}

func TestParallelMatchesSequential(t *testing.T) {
	root := t.TempDir()
	for i := range 20 {
		for j := range 10 {
			writeFile(t, filepath.Join(root, fmt.Sprintf("d%d", i), fmt.Sprintf("e%d", j), "f.bin"), (i+1)*(j+1)*1000)
		}
	}
	seq := WalkSeq(root, NewInodes())
	par := NewWalker(8, nil).Walk(context.Background(), root)
	if seq.Size != par.Size || seq.Files != par.Files || seq.Dirs != par.Dirs {
		t.Errorf("seq=%+v par=%+v", seq, par)
	}
}

func TestWalkCanceled(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "sub", "a"), 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := NewWalker(2, nil).Walk(ctx, root)
	if !r.Partial {
		t.Error("want Partial after cancel")
	}
}

func TestWalkAllSharesHardLinks(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(a, "x"), 1<<20)
	must(t, os.Link(filepath.Join(a, "x"), filepath.Join(b, "x")))

	res := NewWalker(4, nil).WalkAll(context.Background(), []string{a, b})
	if res[0].Path != a || res[1].Path != b {
		t.Fatal("results out of order")
	}
	if total := res[0].Size + res[1].Size; total >= 2<<20 {
		t.Errorf("total=%d counts shared hard link twice", total)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
