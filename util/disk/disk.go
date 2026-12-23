// Package disk tells the file system a path is on and its free space.
package disk

// Usage is a file system's size and free space (what an unprivileged user may still
// write), in bytes; ID tells file systems apart, Mount is where it's mounted (a drive's
// letter on Windows).
type Usage struct {
	ID, Mount   string
	Total, Free int64
}
