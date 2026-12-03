package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/firhaanali/tidy/internal/clean"
	"github.com/firhaanali/tidy/internal/report"
	"github.com/firhaanali/tidy/internal/scan"
	"github.com/firhaanali/tidy/internal/targets"
	"golang.org/x/term"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

const usage = `tidyup — pembersih cache developer yang aman untuk macOS

Pemakaian:
  tidyup scan [--json]               Tampilkan ukuran lokasi cache yang dikenal
  tidyup clean [--yes] <nama...>     Bersihkan cache (default: dry-run)
  tidyup clean [--yes] --all         Bersihkan semua cache yang aman dihapus
  tidyup big [path] [-n 20] [--json] Tampilkan isi terbesar (default ~/Downloads)
  tidyup version                     Tampilkan versi

Konfigurasi: ~/.config/tidy/config.toml
`

type app struct {
	stdout, stderr io.Writer
	stdin          io.Reader
	home           string
	stdinTTY       bool // allow the interactive confirmation prompt
	progress       bool // draw progress on stderr
	targets        func() ([]targets.Target, error)
	disk           func(path string) (report.Disk, error)
	running        func(clean.Proc) bool // nil skips the in-use check
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ctx.Done()
		stop() // a second Ctrl+C kills the process immediately
	}()

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tidyup:", err)
		os.Exit(1)
	}
	a := &app{
		stdout:   os.Stdout,
		stderr:   os.Stderr,
		stdin:    os.Stdin,
		home:     home,
		stdinTTY: isTTY(os.Stdin),
		progress: isTTY(os.Stderr),
		targets:  func() ([]targets.Target, error) { return targets.Load(home) },
		disk:     report.DiskUsage,
		running:  clean.Running,
	}
	os.Exit(a.run(ctx, os.Args[1:]))
}

func (a *app) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.stderr, usage)
		return 2
	}
	switch args[0] {
	case "scan":
		return a.scan(ctx, args[1:])
	case "clean":
		return a.clean(ctx, args[1:])
	case "big":
		return a.big(ctx, args[1:])
	case "version", "--version", "-v":
		fmt.Fprintf(a.stdout, "tidyup %s\n", buildVersion())
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(a.stdout, usage)
		return 0
	default:
		fmt.Fprintf(a.stderr, "tidyup: perintah %q tidak dikenal\n\n%s", args[0], usage)
		return 2
	}
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version // installed via go install ...@vX.Y.Z
	}
	return version
}

func (a *app) errorf(format string, args ...any) {
	fmt.Fprintf(a.stderr, "tidyup: "+format+"\n", args...)
}

func (a *app) newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	return fs
}

// parseFlags allows flags before, between and after positional arguments,
// so both `clean --yes npm` and `clean npm --yes` work.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

func (a *app) diskReport() *report.Disk {
	d, err := a.disk(a.home)
	if err != nil {
		return nil
	}
	return &d
}

// walk scans roots in parallel while showing progress.
func (a *app) walk(ctx context.Context, roots []string) []scan.Result {
	var dirs atomic.Int64
	stop := a.startProgress(&dirs)
	defer stop()
	return scan.NewWalker(0, &dirs).WalkAll(ctx, roots)
}

func (a *app) startProgress(dirs *atomic.Int64) func() {
	if !a.progress {
		return func() {}
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		frames := `|/-\`
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for i := 0; ; i++ {
			select {
			case <-done:
				fmt.Fprint(a.stderr, "\r\033[K")
				return
			case <-tick.C:
				fmt.Fprintf(a.stderr, "\r%c memindai… %d folder", frames[i%len(frames)], dirs.Load())
			}
		}
	}()
	return func() {
		close(done)
		wg.Wait()
	}
}

func isTTY(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
