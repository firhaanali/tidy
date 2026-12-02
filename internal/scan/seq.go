package scan

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// WalkSeq is the simple sequential walker. It is the reference
// implementation the parallel Walker is tested against.
func WalkSeq(root string, inodes *Inodes) Result {
	info, res, ok := lstatRoot(root)
	if !ok {
		return res
	}
	res.Size += allocated(info, inodes)
	if !info.IsDir() {
		res.Files = 1
		return res
	}

	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// Called a second time for a directory whose ReadDir failed,
			// or for an entry that vanished/can't be stat'ed.
			if !errors.Is(err, fs.ErrNotExist) {
				res.Unreadable = append(res.Unreadable, path)
				if path == root {
					res.RootUnreadable = true
				}
			}
			return nil
		}
		if d.IsDir() {
			res.Dirs++
		}
		if path == root {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				res.Unreadable = append(res.Unreadable, path)
			}
			return nil
		}
		res.Size += allocated(fi, inodes)
		if !fi.IsDir() {
			res.Files++
		}
		return nil
	})
	res.Unreadable = sortedUnique(res.Unreadable)
	return res
}
