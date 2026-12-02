package report

import (
	"bytes"
	"strings"
	"testing"
)

func TestHumanSize(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{999, "999 B"},
		{1000, "1.0 kB"},
		{1_500_000, "1.5 MB"},
		{42_000_000_000, "42.0 GB"},
		{3_200_000_000_000, "3.2 TB"},
	}
	for _, tt := range tests {
		if got := HumanSize(tt.in); got != tt.want {
			t.Errorf("HumanSize(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestShortPath(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/Users/a", "~"},
		{"/Users/a/Library/Caches", "~/Library/Caches"},
		{"/opt/x", "/opt/x"},
		{"/Users/ab", "/Users/ab"},
	}
	for _, tt := range tests {
		if got := ShortPath(tt.in, "/Users/a"); got != tt.want {
			t.Errorf("ShortPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestWriteScan(t *testing.T) {
	var buf bytes.Buffer
	WriteScan(&buf, ScanReport{
		Targets: []TargetRow{
			{Name: "npm", Path: "/Users/a/.npm/_cacache", Size: 2_000_000_000, Status: StatusCleanable},
			{Name: "locked", Path: "/Users/a/x", Status: StatusUnreadable},
		},
		Total:   2_000_000_000,
		Partial: true,
	}, "/Users/a")
	out := buf.String()
	for _, want := range []string{"~/.npm/_cacache", "2.0 GB", "aman dihapus", "tidak bisa dibaca", "TOTAL", "parsial"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestDiskUsage(t *testing.T) {
	d, err := DiskUsage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if d.Total <= 0 || d.Free <= 0 || d.Used+d.Free != d.Total {
		t.Errorf("implausible disk usage %+v", d)
	}
}

func TestPrintable(t *testing.T) {
	tests := []struct{ in, want string }{
		{"normal name.dmg", "normal name.dmg"},
		{"unicode ok é", "unicode ok é"},
		{"evil\x1b]0;pwned\x07.txt", `evil\x1b]0;pwned\a.txt`},
		{"new\nline", `new\nline`},
		{"c1 csi \x9b31m", `c1 csi \x9b31m`},
		{"bidi \u202etxt.exe", `bidi \u202etxt.exe`},
	}
	for _, tt := range tests {
		if got := Printable(tt.in); got != tt.want {
			t.Errorf("Printable(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
