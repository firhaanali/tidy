package main

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/firhaanali/tidy/internal/report"
)

// big reports the largest direct children of a path. It never deletes.
func (a *app) big(ctx context.Context, args []string) int {
	fs := a.newFlags("big")
	n := fs.Int("n", 20, "jumlah entri yang ditampilkan")
	jsonOut := fs.Bool("json", false, "output JSON")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return flagExit(err)
	}
	if len(pos) > 1 {
		a.errorf("big hanya menerima satu path")
		return 2
	}
	if *n <= 0 {
		a.errorf("-n harus lebih dari 0")
		return 2
	}

	root := filepath.Join(a.home, "Downloads")
	if len(pos) == 1 {
		root = a.expandPath(pos[0])
	}
	info, err := os.Stat(root)
	if err != nil {
		a.errorf("%v", err)
		return 1
	}

	children := []string{root}
	if info.IsDir() {
		entries, err := os.ReadDir(root)
		if err != nil {
			a.errorf("%s tidak bisa dibaca: %v", root, err)
			return 1
		}
		children = children[:0]
		for _, e := range entries {
			children = append(children, filepath.Join(root, e.Name()))
		}
	}

	results := a.walk(ctx, children)
	rep := report.BigReport{Path: root, Entries: []report.BigRow{}, Partial: ctx.Err() != nil}
	for _, r := range results {
		if !r.Exists {
			continue
		}
		rep.Partial = rep.Partial || r.Partial
		rep.Entries = append(rep.Entries, report.BigRow{
			Name:       filepath.Base(r.Path),
			Path:       r.Path,
			Size:       r.Size,
			IsDir:      r.IsDir,
			Unreadable: len(r.Unreadable) > 0,
		})
	}
	sort.SliceStable(rep.Entries, func(i, j int) bool { return rep.Entries[i].Size > rep.Entries[j].Size })
	if len(rep.Entries) > *n {
		rep.Entries = rep.Entries[:*n]
	}
	rep.Disk = a.diskReport()

	if *jsonOut {
		if err := report.WriteJSON(a.stdout, rep); err != nil {
			a.errorf("%v", err)
			return 1
		}
	} else {
		report.WriteBig(a.stdout, rep, a.home)
	}
	if rep.Partial {
		return 130
	}
	return 0
}

func (a *app) expandPath(p string) string {
	if p == "~" {
		return a.home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(a.home, p[2:])
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}
