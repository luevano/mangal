package cmd

import (
	"errors"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/remote"
)

// errorHint is the CLI's way out of err, "" when it has none: the domain errors say
// what's wrong, the commands and flags are the CLI's.
func errorHint(err error) string {
	var connErr *remote.ConnectError
	switch {
	case errors.As(err, &connErr) && errors.Is(err, remote.ErrUnauthorized) && connErr.Added:
		return "log in: mangal connection login " + remote.ShellArg(connErr.Name)
	case errors.As(err, &connErr) && errors.Is(err, remote.ErrUnauthorized):
		return "add the connection (mangal connection add), then log in (mangal connection login)"
	case errors.As(err, &connErr):
		return "--local works on this machine"
	case errors.Is(err, remote.ErrNoProvider):
		return "--local uses this machine's providers"
	case errors.Is(err, client.ErrNoMetadata):
		return "bind the manga (mangal bind), or set " + config.Download.Metadata.Strict.Key + " = false"
	}
	return ""
}
