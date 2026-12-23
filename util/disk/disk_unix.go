//go:build unix

package disk

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Of is the usage of the file system path is on.
func Of(path string) (Usage, error) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return Usage{}, fmt.Errorf("stat %s: %w", path, err)
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(path, &fs); err != nil {
		return Usage{}, fmt.Errorf("statfs %s: %w", path, err)
	}
	size := int64(fs.Bsize)
	return Usage{ID: fmt.Sprint(st.Dev), Mount: mountOf(path, fmt.Sprint(st.Dev)), Total: int64(fs.Blocks) * size, Free: int64(fs.Bavail) * size}, nil
}

// mountOf is the highest directory over path on the same device (id), "" when it can't be told.
func mountOf(path, id string) string {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	if path, err = filepath.Abs(path); err != nil {
		return ""
	}
	for {
		up := filepath.Dir(path)
		var st unix.Stat_t
		if up == path || unix.Stat(up, &st) != nil || fmt.Sprint(st.Dev) != id {
			return path
		}
		path = up
	}
}
