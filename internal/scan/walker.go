package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
)

// Walker scans directory trees in parallel. Directories are handed to a
// bounded pool of goroutines; when the pool is full the current goroutine
// walks the subdirectory itself, so the walk never blocks on the pool.
type Walker struct {
	sem      chan struct{}
	inodes   *Inodes
	progress *atomic.Int64
}

// NewWalker returns a Walker using up to workers extra goroutines
// (runtime.NumCPU()*4 when workers <= 0). progress, if non-nil, is
// incremented for every directory read.
func NewWalker(workers int, progress *atomic.Int64) *Walker {
	if workers <= 0 {
		workers = runtime.NumCPU() * 4
	}
	return &Walker{
		sem:      make(chan struct{}, workers),
		inodes:   NewInodes(),
		progress: progress,
	}
}

type tally struct {
	root           string
	size           atomic.Int64
	files          atomic.Int64
	dirs           atomic.Int64
	partial        atomic.Bool
	rootUnreadable atomic.Bool
	mu             sync.Mutex
	unreadable     []string
}

func (t *tally) markUnreadable(path string) {
	if path == t.root {
		t.rootUnreadable.Store(true)
	}
	t.mu.Lock()
	t.unreadable = append(t.unreadable, path)
	t.mu.Unlock()
}

// Walk measures root. If ctx is canceled the result so far is returned
// with Partial set.
func (w *Walker) Walk(ctx context.Context, root string) Result {
	info, res, ok := lstatRoot(root)
	if !ok {
		return res
	}
	t := &tally{root: root}
	t.size.Add(allocated(info, w.inodes))
	if !info.IsDir() {
		t.files.Add(1)
	} else {
		var wg sync.WaitGroup
		w.dir(ctx, root, t, &wg)
		wg.Wait()
	}

	res.Size = t.size.Load()
	res.Files = t.files.Load()
	res.Dirs = t.dirs.Load()
	res.Partial = t.partial.Load()
	res.RootUnreadable = t.rootUnreadable.Load()
	res.Unreadable = sortedUnique(t.unreadable)
	return res
}

// WalkAll measures every root concurrently, sharing hard link tracking,
// and returns results in the same order as roots.
func (w *Walker) WalkAll(ctx context.Context, roots []string) []Result {
	type indexed struct {
		i   int
		res Result
	}
	ch := make(chan indexed)
	for i, root := range roots {
		go func() { ch <- indexed{i, w.Walk(ctx, root)} }()
	}
	out := make([]Result, len(roots))
	for range roots {
		r := <-ch
		out[r.i] = r.res
	}
	return out
}

func (w *Walker) dir(ctx context.Context, path string, t *tally, wg *sync.WaitGroup) {
	if ctx.Err() != nil {
		t.partial.Store(true)
		return
	}
	entries, err := readDir(path)
	t.dirs.Add(1)
	if w.progress != nil {
		w.progress.Add(1)
	}
	if err != nil {
		t.markUnreadable(path)
	}

	for _, e := range entries {
		if ctx.Err() != nil {
			t.partial.Store(true)
			return
		}
		p := filepath.Join(path, e.Name())
		info, err := e.Info() // lstat: symlinks are never followed
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				t.markUnreadable(p)
			}
			continue
		}
		t.size.Add(allocated(info, w.inodes))
		if !info.IsDir() {
			t.files.Add(1)
			continue
		}
		select {
		case w.sem <- struct{}{}:
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-w.sem }()
				w.dir(ctx, p, t, wg)
			}()
		default:
			w.dir(ctx, p, t, wg)
		}
	}
}

// readDir reads entries without sorting them (os.ReadDir sorts).
func readDir(path string) ([]fs.DirEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}
