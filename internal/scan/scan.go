// Package scan measures disk usage of directory trees the way du does:
// allocated blocks, hard links counted once, symlinks never followed.
package scan

import (
	"errors"
	"io/fs"
	"os"
	"sort"
	"sync"
	"syscall"
)

// Result is the disk usage of one root path.
type Result struct {
	Path           string
	Size           int64 // bytes allocated on disk (Stat_t.Blocks * 512)
	Files          int64
	Dirs           int64
	Exists         bool
	IsDir          bool
	RootUnreadable bool     // the root itself could not be read
	Unreadable     []string // paths that could not be read (sorted)
	Partial        bool     // scan was canceled before finishing
}

type fileID struct{ dev, ino uint64 }

// Inodes remembers hard-linked files already counted. Share one Inodes
// across all roots of a single scan so a file is counted only once overall.
type Inodes struct {
	mu   sync.Mutex
	seen map[fileID]struct{}
}

func NewInodes() *Inodes {
	return &Inodes{seen: make(map[fileID]struct{})}
}

func (s *Inodes) firstSeen(dev, ino uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := fileID{dev, ino}
	if _, ok := s.seen[id]; ok {
		return false
	}
	s.seen[id] = struct{}{}
	return true
}

// allocated returns the bytes info occupies on disk, or 0 if it is an
// additional hard link to a file that was already counted.
func allocated(info fs.FileInfo, inodes *Inodes) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size()
	}
	if !info.IsDir() && st.Nlink > 1 && !inodes.firstSeen(uint64(st.Dev), st.Ino) {
		return 0
	}
	return st.Blocks * 512
}

func lstatRoot(root string) (fs.FileInfo, Result, bool) {
	res := Result{Path: root}
	info, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, res, false
	}
	res.Exists = true
	if err != nil {
		res.RootUnreadable = true
		res.Unreadable = []string{root}
		return nil, res, false
	}
	res.IsDir = info.IsDir()
	return info, res, true
}

func sortedUnique(paths []string) []string {
	sort.Strings(paths)
	out := paths[:0]
	for i, p := range paths {
		if i == 0 || p != paths[i-1] {
			out = append(out, p)
		}
	}
	return out
}
