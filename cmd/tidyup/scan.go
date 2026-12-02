package main

import (
	"context"
	"sort"

	"github.com/firhaanali/tidy/internal/report"
)

func (a *app) scan(ctx context.Context, args []string) int {
	fs := a.newFlags("scan")
	jsonOut := fs.Bool("json", false, "output JSON")
	pos, err := parseFlags(fs, args)
	if err != nil {
		return flagExit(err)
	}
	if len(pos) > 0 {
		a.errorf("scan tidak menerima argumen: %v", pos)
		return 2
	}

	list, err := a.targets()
	if err != nil {
		a.errorf("%v", err)
		return 1
	}
	paths := make([]string, len(list))
	for i, t := range list {
		paths[i] = t.Path
	}
	results := a.walk(ctx, paths)

	rep := report.ScanReport{Targets: []report.TargetRow{}, Partial: ctx.Err() != nil}
	for i, r := range results {
		if !r.Exists {
			continue
		}
		t := list[i]
		row := report.TargetRow{Name: t.Name, Path: t.Path, Size: r.Size, Unreadable: r.Unreadable}
		switch {
		case r.RootUnreadable:
			row.Status, row.Size, row.Unreadable = report.StatusUnreadable, 0, nil
		case t.Cleaner == nil:
			row.Status = report.StatusReportOnly
		default:
			row.Status, row.Method = report.StatusCleanable, t.Cleaner.Method()
		}
		rep.Total += row.Size
		rep.Partial = rep.Partial || r.Partial
		rep.Targets = append(rep.Targets, row)
	}
	sort.SliceStable(rep.Targets, func(i, j int) bool { return rep.Targets[i].Size > rep.Targets[j].Size })
	rep.Disk = a.diskReport()

	if *jsonOut {
		if err := report.WriteJSON(a.stdout, rep); err != nil {
			a.errorf("%v", err)
			return 1
		}
	} else {
		report.WriteScan(a.stdout, rep, a.home)
	}
	if rep.Partial {
		return 130
	}
	return 0
}
