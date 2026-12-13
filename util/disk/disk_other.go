//go:build !unix && !windows

package disk

import "errors"

// Of is an error here: no way to tell the free space.
func Of(string) (Usage, error) {
	return Usage{}, errors.ErrUnsupported
}
