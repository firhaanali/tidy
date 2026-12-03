package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/firhaanali/tidy/internal/clean"
	"github.com/firhaanali/tidy/internal/report"
	"github.com/firhaanali/tidy/internal/targets"
)

type planItem struct {
	target targets.Target
	size   int64
}

type cleanOpts struct {
	yes         bool // skip the confirmation prompt
	all         bool // every cleanable target present on this machine
	interactive bool // like all, then pick in a checklist
}

func (a *app) clean(ctx context.Context, names []string, opt cleanOpts) int {
	many := opt.all || opt.interactive
	switch {
	case opt.all && opt.interactive:
		a.errorf("--all dan -i tidak bisa digabung")
		return 2
	case many && len(names) > 0:
		a.errorf("--all/-i tidak bisa digabung dengan nama target")
		return 2
	case !many && len(names) == 0:
		a.errorf("sebutkan nama target, misalnya `tidyup clean xcode-derived`, atau pakai --all / -i (lihat `tidyup scan`)")
		return 2
	case opt.interactive && !(a.stdinTTY && a.stdoutTTY):
		a.errorf("-i butuh terminal interaktif")
		return 2
	}

	list, err := a.targets()
	if err != nil {
		a.errorf("%v", err)
		return 1
	}

	// Only names from the known list are accepted; user paths are never deleted.
	var selected []targets.Target
	if many {
		for _, t := range list {
			if t.Cleaner != nil {
				selected = append(selected, t)
			}
		}
	}
	seen := make(map[string]bool)
	for _, name := range names {
		if strings.ContainsAny(name, `/\~`) || filepath.IsAbs(name) {
			a.errorf("%q adalah path; clean hanya menerima nama target yang dikenal (lihat `tidyup scan`)", name)
			return 2
		}
		t, ok := targets.Find(list, name)
		if !ok {
			a.errorf("target %q tidak dikenal (lihat `tidyup scan`)", name)
			return 2
		}
		if !seen[name] {
			seen[name] = true
			selected = append(selected, t)
		}
	}

	var cleanable []targets.Target
	for _, t := range selected {
		if t.Cleaner == nil {
			fmt.Fprintf(a.stdout, "%s: hanya laporan, dilewati (%s)\n", t.Name, t.Impact)
			continue
		}
		cleanable = append(cleanable, t)
	}
	if len(cleanable) == 0 {
		return 0
	}

	paths := make([]string, len(cleanable))
	for i, t := range cleanable {
		paths[i] = t.Path
	}
	results := a.walk(ctx, paths)
	if ctx.Err() != nil {
		fmt.Fprintln(a.stdout, "Dibatalkan, tidak ada yang diubah.")
		return 130
	}

	var plan []planItem
	for i, r := range results {
		t := cleanable[i]
		switch {
		case !r.Exists && many:
			// --all and -i only cover targets present on this machine.
		case !r.Exists:
			fmt.Fprintf(a.stdout, "%s: %s tidak ada, dilewati\n", t.Name, report.ShortPath(t.Path, a.home))
		case r.RootUnreadable:
			fmt.Fprintf(a.stdout, "%s: %s tidak bisa dibaca, dilewati\n", t.Name, report.ShortPath(t.Path, a.home))
		default:
			plan = append(plan, planItem{t, r.Size})
		}
	}
	if len(plan) == 0 {
		if many {
			fmt.Fprintln(a.stdout, "Tidak ada cache yang bisa dibersihkan.")
		}
		return 0
	}

	sort.SliceStable(plan, func(i, j int) bool { return plan[i].size > plan[j].size })

	if opt.interactive {
		plan, err = a.pick(ctx, plan)
		if errors.Is(err, errPickInterrupted) || ctx.Err() != nil {
			fmt.Fprintln(a.stdout, "Dibatalkan, tidak ada yang diubah.")
			return 130
		}
		if err != nil {
			a.errorf("%v", err)
			return 1
		}
		if len(plan) == 0 {
			fmt.Fprintln(a.stdout, "Tidak ada yang dipilih, tidak ada yang diubah.")
			return 0
		}
	}

	a.writePlan(plan)
	a.warnInUse(plan)

	if !opt.yes {
		if !a.stdinTTY {
			fmt.Fprintln(a.stdout, "\nDry-run: tidak ada yang diubah. Jalankan ulang dengan --yes untuk membersihkan.")
			return 0
		}
		if !a.confirm() {
			fmt.Fprintln(a.stdout, "Dibatalkan, tidak ada yang diubah.")
			return 0
		}
	}

	return a.execute(ctx, plan)
}

func (a *app) writePlan(plan []planItem) {
	fmt.Fprintln(a.stdout, "Rencana:")
	tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAMA\tPATH\tCARA\tPERKIRAAN\tDAMPAK")
	var total int64
	exact := true
	for _, p := range plan {
		exact = exact && p.target.Cleaner.ExactEstimate()
		total += p.size
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", p.target.Name, report.ShortPath(p.target.Path, a.home),
			p.target.Cleaner.Method(), estimate(p), p.target.Impact)
	}
	tw.Flush()
	totalStr := report.HumanSize(total)
	if !exact {
		totalStr = "≤ " + totalStr
	}
	fmt.Fprintf(a.stdout, "Perkiraan ruang kembali: %s\n", totalStr)
}

// warnInUse warns when a program using a planned cache is running;
// cleaning under it can break an in-progress build.
func (a *app) warnInUse(plan []planItem) {
	if a.running == nil {
		return
	}
	checked := make(map[string]bool)
	for _, p := range plan {
		for _, proc := range p.target.InUse {
			if checked[proc.Label] {
				continue
			}
			checked[proc.Label] = true
			if a.running(proc) {
				fmt.Fprintf(a.stdout, "⚠ %s sedang berjalan; sebaiknya tutup dulu agar build yang sedang jalan tidak gagal (%s).\n",
					proc.Label, p.target.Name)
			}
		}
	}
}

func (a *app) confirm() bool {
	fmt.Fprint(a.stdout, "\nLanjutkan? [y/N] ")
	line, _ := bufio.NewReader(a.stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "ya", "yes":
		return true
	}
	return false
}

func (a *app) execute(ctx context.Context, plan []planItem) int {
	fmt.Fprintln(a.stdout)
	failed, trashed := false, false
	for _, p := range plan {
		t := p.target
		err := clean.CheckPath(t.Path, a.home)
		if err == nil {
			err = t.Cleaner.Clean(ctx, t.Path)
		}
		switch {
		case err == nil:
			fmt.Fprintf(a.stdout, "✓ %s\n", t.Name)
			if _, ok := t.Cleaner.(clean.Trash); ok {
				trashed = true
			}
		case errors.Is(err, clean.ErrNotInstalled):
			fmt.Fprintf(a.stdout, "- %s: dilewati, %v\n", t.Name, err)
		default:
			fmt.Fprintf(a.stdout, "✗ %s: %v\n", t.Name, err)
			failed = true
		}
		if ctx.Err() != nil {
			fmt.Fprintln(a.stdout, "Dibatalkan.")
			return 130
		}
	}
	if trashed {
		fmt.Fprintln(a.stdout, "\nFolder dipindah ke Trash. Ruang disk baru kembali setelah Trash dikosongkan;")
		fmt.Fprintln(a.stdout, "sebelum itu bisa dipulihkan lewat \"Put Back\" di Finder.")
	}
	if failed {
		return 1
	}
	return 0
}
