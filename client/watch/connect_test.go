package watch

import (
	"errors"
	"fmt"
	"testing"

	"github.com/luevano/mangal/v5/storage"
)

// TestAPIErrorMatchesRunErrors: the remote's run errors match the storage ones, as local.
func TestAPIErrorMatchesRunErrors(t *testing.T) {
	for _, local := range []error{storage.ErrRunNotFound, storage.ErrRunUnfinished, ErrNotFound, ErrBusy, ErrExists} {
		remote := &APIError{Code: ErrorCode(fmt.Errorf("x: %w", local))}
		if !errors.Is(remote, local) {
			t.Errorf("%v: code %q doesn't match it", local, remote.Code)
		}
	}
	if remote := (&APIError{Code: ErrorCode(storage.ErrRunNotFound)}); !errors.Is(remote, ErrNotFound) || errors.Is(remote, ErrBusy) {
		t.Errorf("run not found: %+v", remote)
	}
}
