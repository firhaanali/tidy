// Package clean removes cache directories, either by moving them to the
// Trash or by running the tool's own cleanup command.
package clean

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var (
	ErrNotInstalled = errors.New("tidak terpasang")
	ErrUnsafePath   = errors.New("path tidak aman")
)

// Cleaner frees the space used by one cache location.
type Cleaner interface {
	Clean(ctx context.Context, path string) error
	// Method describes how the cache is cleaned, e.g. "Trash".
	Method() string
	// ExactEstimate reports whether the scanned size is exactly what
	// gets freed (true) or only an upper bound (false).
	ExactEstimate() bool
}

// Runner runs an external program. Tests replace it with a fake.
// dir is the working directory; empty means the current one.
type Runner func(ctx context.Context, dir, name string, args ...string) error

func execRun(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local") // never download a toolchain
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

// Trash moves the path to the user's Trash. It uses the system trash tool
// (macOS 15+), which needs no Automation permission, and falls back to
// Finder via osascript on older macOS.
type Trash struct {
	Run Runner // nil uses os/exec
}

// trashBin is a variable so tests can simulate older macOS.
var trashBin = "/usr/bin/trash"

// The path is passed as an argv item, never interpolated into the script.
var trashScript = []string{
	"-e", "on run argv",
	"-e", `tell application "Finder" to delete (POSIX file (item 1 of argv) as alias)`,
	"-e", "end run",
}

func (c Trash) Clean(ctx context.Context, path string) error {
	run := c.Run
	if run == nil {
		run = execRun
	}
	if _, err := os.Stat(trashBin); err == nil {
		// -s: fail instead of silently skipping an item it could not move.
		if err := run(ctx, "", trashBin, "-s", path); err != nil {
			return fmt.Errorf("pindah ke Trash gagal: %w", err)
		}
		return nil
	}
	args := append(append([]string{}, trashScript...), path)
	if err := run(ctx, "", "osascript", args...); err != nil {
		return fmt.Errorf("pindah ke Trash gagal (izinkan terminal mengontrol Finder di System Settings › Privacy & Security › Automation): %w", err)
	}
	return nil
}

func (Trash) Method() string      { return "Trash" }
func (Trash) ExactEstimate() bool { return true }

// Command runs the tool's official cleanup command. Bins lists
// alternative executable names; the first one found in PATH is used.
type Command struct {
	Bins []string
	Args []string
	Run  Runner // nil uses os/exec
}

func (c Command) Clean(ctx context.Context, _ string) error {
	bin, err := c.find()
	if err != nil {
		return err
	}
	run := c.Run
	if run == nil {
		run = execRun
	}
	dir, err := emptyWorkDir()
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := run(ctx, dir, bin, c.Args...); err != nil {
		return fmt.Errorf("%s %s: %w", bin, strings.Join(c.Args, " "), err)
	}
	return nil
}

// emptyWorkDir creates the directory cleanup commands run from. Tools like
// yarn, npm, go and deno read project config (.yarnrc.yml yarnPath, .npmrc,
// go.mod toolchain) from the working directory and its parents, so it must
// be empty and live under a parent only the user can write to; a shared
// TMPDIR such as /tmp would let other users plant config there.
func emptyWorkDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	parent := filepath.Join(cache, "tidyup")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(parent, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, "run-")
}

func (c Command) find() (string, error) {
	for _, b := range c.Bins {
		if _, err := exec.LookPath(b); err == nil {
			return b, nil
		}
	}
	return "", fmt.Errorf("%s: %w", c.Bins[0], ErrNotInstalled)
}

func (c Command) Method() string {
	return strings.Join(append([]string{c.Bins[0]}, c.Args...), " ")
}

func (Command) ExactEstimate() bool { return false }

// Proc identifies a running program that uses a cache.
type Proc struct {
	Label   string // shown to the user, e.g. "Xcode"
	Pattern string // pgrep pattern
	FullCmd bool   // match against the full command line (pgrep -f) instead of the exact name (-x)
}

// Running reports whether a process matching p is running.
func Running(p Proc) bool {
	flag := "-x"
	if p.FullCmd {
		flag = "-f"
	}
	return exec.Command("pgrep", "-q", flag, p.Pattern).Run() == nil
}

// CheckPath allows deleting path only if it lies strictly inside home and
// resolves, after following symlinks, to exactly the same location. Any
// symlinked component pointing elsewhere makes the path unsafe.
func CheckPath(path, home string) error {
	if !filepath.IsAbs(path) || !filepath.IsAbs(home) {
		return fmt.Errorf("%w: %s bukan path absolut", ErrUnsafePath, path)
	}
	rel, err := filepath.Rel(filepath.Clean(home), filepath.Clean(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %s harus berada di dalam %s", ErrUnsafePath, path, home)
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsafePath, err)
	}
	got, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsafePath, err)
	}
	if want := filepath.Join(realHome, rel); got != want {
		return fmt.Errorf("%w: %s mengarah ke %s lewat symlink", ErrUnsafePath, path, got)
	}
	return nil
}
