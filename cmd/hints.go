package cmd

import (
	"errors"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/i18n"
)

// errorHint is the CLI's way out of err, "" when it has none: the domain errors say
// what's wrong, the commands and flags are the CLI's.
func errorHint(err error) string {
	var connErr *remote.ConnectError
	switch {
	case errors.As(err, &connErr) && errors.Is(err, remote.ErrUnauthorized) && connErr.Added:
		return i18n.T("cli.hints.log_in", map[string]string{"command": "mangal connection login " + remote.ShellArg(connErr.Name)})
	case errors.As(err, &connErr) && errors.Is(err, remote.ErrUnauthorized):
		return i18n.T("cli.hints.add_connection", nil)
	case errors.As(err, &connErr):
		return i18n.T("cli.hints.local", nil)
	case errors.Is(err, remote.ErrNoProvider):
		return i18n.T("cli.hints.local_providers", nil)
	case errors.Is(err, client.ErrNoMetadata):
		return i18n.T("cli.hints.bind", map[string]string{"key": config.Download.Metadata.Strict.Key})
	}
	return ""
}
