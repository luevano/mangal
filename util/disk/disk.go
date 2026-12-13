// Package disk tells the file system a path is on and its free space.
package disk

// Usage is a file system's size and free space (what an unprivileged user may still
// write), in bytes; ID tells file systems apart.
type Usage struct {
	ID          string
	Total, Free int64
}
