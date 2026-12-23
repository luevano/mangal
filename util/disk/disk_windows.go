package disk

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Of is the usage of the volume path is on.
func Of(path string) (Usage, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return Usage{}, err
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
		return Usage{}, fmt.Errorf("free space of %s: %w", path, err)
	}
	abs, _ := filepath.Abs(path)
	return Usage{ID: filepath.VolumeName(abs), Mount: filepath.VolumeName(abs), Total: int64(total), Free: int64(free)}, nil
}
