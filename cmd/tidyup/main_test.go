package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/firhaanali/tidy/internal/clean"
	"github.com/firhaanali/tidy/internal/report"
	"github.com/firhaanali/tidy/internal/targets"
)

// fakeCleaner records calls instead of deleting.
type fakeCleaner struct {
	calls *[]string
	exact bool
}

func (f fakeCleaner) Clean(_ context.Context, path string) error {
	*f.calls = append(*f.calls, path)
	return nil
}
func (f fakeCleaner) Method() string      { return "fake" }
func (f fakeCleaner) ExactEstimate() bool { return f.exact }

type testEnv struct {
	app    *app
	home   string
	stdout *bytes.Buffer
	stderr *bytes.Buffer
	calls  []string
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	home := t.TempDir()
	e := &testEnv{home: home, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	cache := filepath.Join(home, "Library", "Caches", "foo")
	writeFile(t, filepath.Join(cache, "a.bin"), 200_000)
	writeFile(t, filepath.Join(home, "archives", "b.bin"), 100_000)

	list := []targets.Target{
		{Name: "foo", Path: cache, Cleaner: fakeCleaner{calls: &e.calls, exact: true}, Impact: "diunduh ulang"},
		{Name: "archives", Path: filepath.Join(home, "archives"), Impact: "berisi data"},
		{Name: "missing", Path: filepath.Join(home, "missing"), Cleaner: fakeCleaner{calls: &e.calls}},
	}
	e.app = &app{
		stdout:  e.stdout,
		stderr:  e.stderr,
		stdin:   strings.NewReader(""),
		home:    home,
		targets: func() ([]targets.Target, error) { return list, nil },
		disk:    func(string) (report.Disk, error) { return report.Disk{Total: 1000, Used: 600, Free: 400}, nil },
	}
	return e
}

func (e *testEnv) run(args ...string) int {
	return e.app.run(context.Background(), args)
}

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBasicCommands(t *testing.T) {
	tests := []struct {
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{[]string{"version"}, 0, "tidyup dev\n", ""},
		{[]string{"--version"}, 0, "tidyup dev\n", ""},
		{[]string{"help"}, 0, "Pemakaian:", ""},
		{nil, 2, "", "Pemakaian:"},
		{[]string{"nope"}, 2, "", `perintah "nope" tidak dikenal`},
		{[]string{"scan", "extra"}, 2, "", "tidak menerima argumen"},
		{[]string{"big", "-n", "0"}, 2, "", "-n harus"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			e := newEnv(t)
			if code := e.run(tt.args...); code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if !strings.Contains(e.stdout.String(), tt.wantStdout) {
				t.Errorf("stdout = %q, want contains %q", e.stdout, tt.wantStdout)
			}
			if !strings.Contains(e.stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want contains %q", e.stderr, tt.wantStderr)
			}
		})
	}
}

func TestScanTable(t *testing.T) {
	e := newEnv(t)
	if code := e.run("scan"); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, e.stderr)
	}
	out := e.stdout.String()
	for _, want := range []string{"Disk:", "foo", "aman dihapus", "archives", "hanya laporan", "TOTAL"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "missing") {
		t.Error("nonexistent target should be skipped")
	}
	if strings.Index(out, "foo") > strings.Index(out, "archives") {
		t.Error("rows not sorted largest first")
	}
}

func TestScanJSON(t *testing.T) {
	e := newEnv(t)
	if code := e.run("scan", "--json"); code != 0 {
		t.Fatalf("code=%d", code)
	}
	var rep report.ScanReport
	if err := json.Unmarshal(e.stdout.Bytes(), &rep); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, e.stdout)
	}
	if len(rep.Targets) != 2 || rep.Targets[0].Name != "foo" || rep.Targets[0].Status != report.StatusCleanable {
		t.Errorf("targets = %+v", rep.Targets)
	}
	if rep.Total != rep.Targets[0].Size+rep.Targets[1].Size || rep.Disk == nil {
		t.Errorf("report = %+v", rep)
	}
}

func TestCleanRejectsPaths(t *testing.T) {
	for _, arg := range []string{"/Users/x/Documents", "~/Library", "../foo", "unknown"} {
		t.Run(arg, func(t *testing.T) {
			e := newEnv(t)
			if code := e.run("clean", "--yes", arg); code != 2 {
				t.Errorf("code=%d, want 2", code)
			}
			if len(e.calls) != 0 {
				t.Error("cleaner was called")
			}
		})
	}
}

func TestCleanDryRunByDefault(t *testing.T) {
	e := newEnv(t)
	if code := e.run("clean", "foo"); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, e.stderr)
	}
	if len(e.calls) != 0 {
		t.Error("dry-run must not clean")
	}
	out := e.stdout.String()
	for _, want := range []string{"Rencana:", "kB", "Dry-run", "--yes"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestCleanInteractive(t *testing.T) {
	for _, tt := range []struct {
		answer string
		want   int
	}{{"y\n", 1}, {"n\n", 0}, {"\n", 0}} {
		e := newEnv(t)
		e.app.stdinTTY = true
		e.app.stdin = strings.NewReader(tt.answer)
		e.run("clean", "foo")
		if len(e.calls) != tt.want {
			t.Errorf("answer %q: %d calls, want %d", tt.answer, len(e.calls), tt.want)
		}
	}
}

func TestCleanYes(t *testing.T) {
	e := newEnv(t)
	if code := e.run("clean", "foo", "--yes", "archives", "missing"); code != 0 {
		t.Fatalf("code=%d stdout=%s", code, e.stdout)
	}
	if len(e.calls) != 1 || e.calls[0] != filepath.Join(e.home, "Library", "Caches", "foo") {
		t.Errorf("calls = %v", e.calls)
	}
	out := e.stdout.String()
	for _, want := range []string{"archives: hanya laporan", "missing: ~/missing tidak ada", "✓ foo"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestCleanRefusesSymlinkedTarget(t *testing.T) {
	e := newEnv(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "x"), 10)
	link := filepath.Join(e.home, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	e.app.targets = func() ([]targets.Target, error) {
		return []targets.Target{{Name: "linked", Path: link, Cleaner: fakeCleaner{calls: &e.calls, exact: true}}}, nil
	}
	if code := e.run("clean", "linked", "--yes"); code != 1 {
		t.Errorf("code=%d, want 1\n%s", code, e.stdout)
	}
	if len(e.calls) != 0 {
		t.Error("cleaner called on symlinked path")
	}
	if !strings.Contains(e.stdout.String(), clean.ErrUnsafePath.Error()) {
		t.Errorf("stdout = %s", e.stdout)
	}
}

func TestCleanUpperBoundEstimate(t *testing.T) {
	e := newEnv(t)
	e.app.targets = func() ([]targets.Target, error) {
		return []targets.Target{{Name: "foo", Path: filepath.Join(e.home, "Library", "Caches", "foo"), Cleaner: fakeCleaner{calls: &e.calls}}}, nil
	}
	e.run("clean", "foo")
	if !strings.Contains(e.stdout.String(), "≤ ") {
		t.Errorf("want ≤ estimate:\n%s", e.stdout)
	}
}

func TestCleanAll(t *testing.T) {
	e := newEnv(t)
	if code := e.run("clean", "--all", "--yes"); code != 0 {
		t.Fatalf("code=%d stdout=%s", code, e.stdout)
	}
	// foo is cleaned; archives is report only; missing is silently skipped.
	if len(e.calls) != 1 || !strings.HasSuffix(e.calls[0], "foo") {
		t.Errorf("calls = %v", e.calls)
	}
	out := e.stdout.String()
	if strings.Contains(out, "archives") || strings.Contains(out, "missing") {
		t.Errorf("--all should list only present cleanable targets:\n%s", out)
	}

	e = newEnv(t)
	if code := e.run("clean", "--all", "foo"); code != 2 {
		t.Errorf("--all with names: code=%d, want 2", code)
	}

	e = newEnv(t)
	e.run("clean", "--all")
	if len(e.calls) != 0 || !strings.Contains(e.stdout.String(), "Dry-run") {
		t.Errorf("--all without --yes must be dry-run:\n%s", e.stdout)
	}
}

func TestCleanInteractivePick(t *testing.T) {
	e := newEnv(t)
	e.app.stdinTTY, e.app.stdoutTTY = true, true
	var offered []planItem
	e.app.pick = func(_ context.Context, plan []planItem) ([]planItem, error) {
		offered = plan
		return plan, nil
	}
	e.app.stdin = strings.NewReader("y\n")
	if code := e.run("clean", "-i"); code != 0 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, e.stdout, e.stderr)
	}
	// Only present, cleanable targets are offered; the prompt still applies.
	if names(offered) != "foo" || len(e.calls) != 1 {
		t.Errorf("offered=%q calls=%v", names(offered), e.calls)
	}

	e = newEnv(t)
	e.app.stdinTTY, e.app.stdoutTTY = true, true
	e.app.pick = func(context.Context, []planItem) ([]planItem, error) { return nil, nil }
	e.run("clean", "-i", "--yes")
	if len(e.calls) != 0 || !strings.Contains(e.stdout.String(), "Tidak ada yang dipilih") {
		t.Errorf("calls=%v stdout=%s", e.calls, e.stdout)
	}

	// Ctrl+C in the picker cancels with 130 like everywhere else.
	e = newEnv(t)
	e.app.stdinTTY, e.app.stdoutTTY = true, true
	e.app.pick = func(context.Context, []planItem) ([]planItem, error) { return nil, errPickInterrupted }
	if code := e.run("clean", "-i", "--yes"); code != 130 || len(e.calls) != 0 {
		t.Errorf("code=%d calls=%v", code, e.calls)
	}
}

func TestCleanFlagConflicts(t *testing.T) {
	tests := []struct {
		args []string
		tty  bool
		want string
	}{
		{[]string{"clean", "-i"}, false, "terminal interaktif"},
		{[]string{"clean", "-i", "--stdout-not-tty"}, true, "terminal interaktif"},
		{[]string{"clean", "-i", "--all"}, true, "tidak bisa digabung"},
		{[]string{"clean", "-i", "foo"}, true, "tidak bisa digabung"},
		{[]string{"clean"}, false, "sebutkan nama target"},
		{[]string{"big", "-n", "abc"}, false, "invalid argument"},
		{[]string{"clean", "--nope"}, false, "unknown flag"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.app.stdinTTY = tt.tty
			e.app.stdoutTTY = tt.tty
			args := tt.args
			if args[len(args)-1] == "--stdout-not-tty" {
				args = args[:len(args)-1]
				e.app.stdoutTTY = false
			}
			if code := e.run(args...); code != 2 {
				t.Errorf("code=%d, want 2", code)
			}
			if !strings.Contains(e.stderr.String(), tt.want) {
				t.Errorf("stderr = %q, want contains %q", e.stderr, tt.want)
			}
			if len(e.calls) != 0 {
				t.Error("cleaner called")
			}
		})
	}
}

func TestCleanWarnsWhenInUse(t *testing.T) {
	e := newEnv(t)
	cache := filepath.Join(e.home, "Library", "Caches", "foo")
	procs := []clean.Proc{{Label: "Xcode", Pattern: "Xcode"}, {Label: "Idle", Pattern: "idle"}}
	e.app.targets = func() ([]targets.Target, error) {
		return []targets.Target{{Name: "foo", Path: cache, Cleaner: fakeCleaner{calls: &e.calls, exact: true}, InUse: procs}}, nil
	}
	e.app.running = func(p clean.Proc) bool { return p.Label == "Xcode" }

	e.run("clean", "foo")
	out := e.stdout.String()
	if !strings.Contains(out, "⚠ Xcode sedang berjalan") || strings.Contains(out, "Idle") {
		t.Errorf("stdout = %s", out)
	}
}

func TestBig(t *testing.T) {
	e := newEnv(t)
	dl := filepath.Join(e.home, "Downloads")
	writeFile(t, filepath.Join(dl, "small.txt"), 1_000)
	writeFile(t, filepath.Join(dl, "huge.dmg"), 500_000)
	writeFile(t, filepath.Join(dl, "folder", "x"), 200_000)

	if code := e.run("big", "--json", "-n", "2"); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, e.stderr)
	}
	var rep report.BigReport
	if err := json.Unmarshal(e.stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Entries) != 2 || rep.Entries[0].Name != "huge.dmg" || rep.Entries[1].Name != "folder" || !rep.Entries[1].IsDir {
		t.Errorf("entries = %+v", rep.Entries)
	}

	e.stdout.Reset()
	if code := e.run("big", "~/Downloads"); code != 0 || !strings.Contains(e.stdout.String(), "folder/") {
		t.Errorf("code=%d out=%s", code, e.stdout)
	}
}

func TestBigCanceled(t *testing.T) {
	e := newEnv(t)
	writeFile(t, filepath.Join(e.home, "Downloads", "d", "x"), 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := e.app.run(ctx, []string{"big"}); code != 130 {
		t.Errorf("code=%d, want 130", code)
	}
	if !strings.Contains(e.stdout.String(), "parsial") {
		t.Errorf("stdout = %s", e.stdout)
	}
}
