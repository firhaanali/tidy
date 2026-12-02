// Package report formats scan results as tables or JSON.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"unicode"
	"unicode/utf8"
)

// HumanSize formats bytes in decimal units like Finder (1 GB = 10^9 B).
func HumanSize(b int64) string {
	const unit = 1000
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "kMGTPE"[exp])
}

// Printable escapes anything not safely printable (control and format
// characters, invalid UTF-8) so file names cannot inject terminal escape
// sequences or bidi overrides into the output.
func Printable(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return r != ' ' && !unicode.IsPrint(r) }) {
		return s
	}
	q := strconv.Quote(s)
	return q[1 : len(q)-1]
}

// ShortPath replaces the home prefix with ~ and makes the result printable.
func ShortPath(path, home string) string {
	if path == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return Printable("~/" + rel)
	}
	return Printable(path)
}

// Disk is the space of the volume holding the user's data.
type Disk struct {
	Total int64 `json:"total_bytes"`
	Used  int64 `json:"used_bytes"`
	Free  int64 `json:"free_bytes"`
}

// DiskUsage reads the volume of path. On APFS the data volume shares its
// container with the system volume, so Used is total minus available.
func DiskUsage(path string) (Disk, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return Disk{}, err
	}
	bs := int64(s.Bsize)
	total := int64(s.Blocks) * bs
	free := int64(s.Bavail) * bs
	return Disk{Total: total, Used: total - free, Free: free}, nil
}

func WriteDisk(w io.Writer, d Disk) {
	pct := 0.0
	if d.Total > 0 {
		pct = float64(d.Used) / float64(d.Total) * 100
	}
	fmt.Fprintf(w, "Disk: %s total, %s terpakai (%.0f%%), %s sisa\n\n",
		HumanSize(d.Total), HumanSize(d.Used), pct, HumanSize(d.Free))
}

// Target statuses (JSON values).
const (
	StatusCleanable  = "cleanable"
	StatusReportOnly = "report_only"
	StatusUnreadable = "unreadable"
)

var statusLabel = map[string]string{
	StatusCleanable:  "aman dihapus",
	StatusReportOnly: "hanya laporan",
	StatusUnreadable: "tidak bisa dibaca",
}

type TargetRow struct {
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Size       int64    `json:"size_bytes"`
	Status     string   `json:"status"`
	Method     string   `json:"method,omitempty"`
	Unreadable []string `json:"unreadable,omitempty"`
}

type ScanReport struct {
	Disk    *Disk       `json:"disk,omitempty"`
	Targets []TargetRow `json:"targets"`
	Total   int64       `json:"total_bytes"`
	Partial bool        `json:"partial"`
}

func WriteScan(w io.Writer, r ScanReport, home string) {
	if r.Disk != nil {
		WriteDisk(w, *r.Disk)
	}
	if len(r.Targets) == 0 {
		fmt.Fprintln(w, "Tidak ada lokasi cache yang ditemukan.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAMA\tPATH\tUKURAN\tSTATUS")
	for _, t := range r.Targets {
		size := HumanSize(t.Size)
		status := statusLabel[t.Status]
		if t.Status == StatusUnreadable {
			size = "-"
		} else if len(t.Unreadable) > 0 {
			status += fmt.Sprintf(" (%d folder tidak bisa dibaca)", len(t.Unreadable))
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", t.Name, ShortPath(t.Path, home), size, status)
	}
	fmt.Fprintf(tw, "\tTOTAL\t%s\t\n", HumanSize(r.Total))
	tw.Flush()
	writePartial(w, r.Partial)
}

type BigRow struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size_bytes"`
	IsDir      bool   `json:"is_dir"`
	Unreadable bool   `json:"unreadable"`
}

type BigReport struct {
	Disk    *Disk    `json:"disk,omitempty"`
	Path    string   `json:"path"`
	Entries []BigRow `json:"entries"`
	Partial bool     `json:"partial"`
}

func WriteBig(w io.Writer, r BigReport, home string) {
	if r.Disk != nil {
		WriteDisk(w, *r.Disk)
	}
	fmt.Fprintf(w, "Terbesar di %s:\n\n", ShortPath(r.Path, home))
	if len(r.Entries) == 0 {
		fmt.Fprintln(w, "(kosong)")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	for _, e := range r.Entries {
		name := Printable(e.Name)
		if e.IsDir {
			name += "/"
		}
		note := ""
		if e.Unreadable {
			note = "  (sebagian tidak bisa dibaca)"
		}
		fmt.Fprintf(tw, "%s\t  %s%s\n", HumanSize(e.Size), name, note)
	}
	tw.Flush()
	writePartial(w, r.Partial)
}

func writePartial(w io.Writer, partial bool) {
	if partial {
		fmt.Fprintln(w, "\nDibatalkan: hasil di atas parsial.")
	}
}

func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
