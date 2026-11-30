package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// LocalConnection is the connection's value for this machine's own backend.
const LocalConnection = "local"

// Connection is the backend the frontends (TUI, CLI) use. It's not validated at startup:
// mangal serve never reads it, a bad value is the frontends' error when they connect.
var Connection = reg(entry[string, string]{
	Key:         "connection",
	Default:     LocalConnection,
	Description: "The backend the TUI and the CLI use: local (this machine), or a server of connections by its name or address (mangal connection use). --remote and --local for one run. mangal serve ignores it.",
})

// Conn is a server of the connections: its address, a nickname (optional) and the login
// it uses there (a user, or an API token's name; empty: its only one).
type Conn struct {
	Address, Name, User string
}

// Label is how the connection is shown and named: its nickname, else its address.
func (c Conn) Label() string {
	if c.Name != "" {
		return c.Name
	}
	return c.Address
}

// Connections are the servers added, in the order they were.
var Connections = reg(entry[[]any, []Conn]{
	Key:     "connections",
	Default: []Conn{},
	Description: "The mangal serve servers added (mangal connection add), one [[connections]] table each: address, name (a nickname, optional) and user (the login it uses). " +
		"Their logins are saved apart (mangal connection login).",
	Coerce: func(a any) ([]any, error) {
		switch v := a.(type) {
		case []map[string]any:
			list := make([]any, len(v))
			for n, m := range v {
				list[n] = m
			}
			return list, nil
		case map[string]any:
			// 5.29.2's table of names: nas = 'http://nas.lan:6977'
			list := []any{}
			for _, name := range slices.Sorted(maps.Keys(v)) {
				list = append(list, map[string]any{"address": v[name], "name": name})
			}
			return list, nil
		case string:
			list := []any{}
			if strings.TrimSpace(v) == "" {
				return list, nil
			}
			if err := json.Unmarshal([]byte(v), &list); err != nil {
				return nil, fmt.Errorf("connections: a JSON array of tables: %w", err)
			}
			return list, nil
		}
		return nil, fmt.Errorf("%v (%T) isn't an array of tables", a, a)
	},
	Unmarshal: func(raw []any) ([]Conn, error) {
		out := make([]Conn, 0, len(raw))
		for _, item := range raw {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("a connection: expected a table, got %T", item)
			}
			var c Conn
			for k, v := range m {
				s, ok := v.(string)
				if !ok {
					return nil, fmt.Errorf("a connection's %s: expected a string, got %T", k, v)
				}
				switch k {
				case "address":
					c.Address = s
				case "name":
					c.Name = s
				case "user":
					c.User = s
				default:
					return nil, fmt.Errorf("a connection: no key %q (address, name, user)", k)
				}
			}
			if c.Address == "" {
				return nil, errors.New("a connection without an address")
			}
			out = append(out, c)
		}
		return out, nil
	},
	Marshal: func(conns []Conn) ([]any, error) {
		raw := make([]any, len(conns))
		for n, c := range conns {
			m := map[string]any{"address": c.Address}
			if c.Name != "" {
				m["name"] = c.Name
			}
			if c.User != "" {
				m["user"] = c.User
			}
			raw[n] = m
		}
		return raw, nil
	},
	Validate: func(conns []Conn) error {
		for _, c := range conns {
			if c.Name != "" {
				if err := ValidConnectionName(c.Name); err != nil {
					return err
				}
			}
		}
		return nil
	},
})

// ValidConnectionName says why name can't be a connection's nickname: it must never read
// as local or an address.
func ValidConnectionName(name string) error {
	switch {
	case name == "" || strings.EqualFold(name, LocalConnection):
		return fmt.Errorf("%q can't name a connection", name)
	case strings.ContainsAny(name, ":/") || strings.TrimSpace(name) != name:
		return fmt.Errorf("connection name %q: no colons or slashes, nothing around it", name)
	}
	return nil
}

type configRemote struct {
	// Token is the connection's API token, else the connection's saved login.
	Token   *entry[string, string]
	CAFile  *entry[string, string]
	Timeout *entry[string, string]
	// ReadCache is where the chapters fetched to read go, ReadCacheSize its limit.
	ReadCache     *entry[string, string]
	ReadCacheSize *entry[string, int64]
}

var Remote = configRemote{
	Token: reg(entry[string, string]{
		Key:         "remote.token",
		Description: "API token (`mangal token add` on the server) for the connection, only sent there; normally a connection's login instead (`mangal connection login`) (MANGAL_REMOTE_TOKEN for one run).",
		Secret:      true,
	}),
	CAFile: pathEntry("remote.ca_file", "",
		"A CA or certificate file (PEM) to trust for the remote server's HTTPS besides the system's (a self-signed or private CA).", false),
	Timeout: durationEntry("remote.timeout", "30s",
		"How long a request to the remote server may take (0 for no limit).", false),
	ReadCache: pathEntry("remote.read_cache", "",
		"Where a remote TUI keeps the chapters it fetches from the server to read (a private folder). Empty: `remote` in the cache directory (cache.path).", false),
	ReadCacheSize: sizeEntry("remote.read_cache_size", "1GB",
		"How much remote.read_cache keeps: the chapters read longest ago are removed past it (0 for no limit)."),
}
