//go:build unix

package disk

import (
	"fmt"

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
	return Usage{ID: fmt.Sprint(st.Dev), Total: int64(fs.Blocks) * size, Free: int64(fs.Bavail) * size}, nil
}
