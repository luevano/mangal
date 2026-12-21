package core

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/manager"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// Config is mangal's config, the providers' settings included: the secrets are masked,
// setting writes the key where it's stored: the config file (created when there's none,
// the rest of it left as it is) or the data database.
type Config interface {
	List(ctx context.Context) ([]ConfigEntry, error)
	// Get is the key's entry, a *NotFoundError for an unknown key.
	Get(ctx context.Context, key string) (ConfigEntry, error)
	// Set validates the value (as in the file, typed, or a string) and writes it.
	Set(ctx context.Context, key string, value any) (ConfigEntry, error)
	// History is the changes of the database keys (key "" for all), newest first, at most
	// limit (0 for all). The keys in mangal.toml have none.
	History(ctx context.Context, key string, limit int) ([]ConfigChange, error)
	// Undo sets the change's key back to its old value, recorded as a change of its own;
	// refused when the key changed after it, or it's a secret's.
	Undo(ctx context.Context, id int64) (ConfigEntry, error)
	// Export is the database keys as TOML (secrets left out), for ImportPlan.
	Export(ctx context.Context) ([]byte, error)
	// ImportPlan is what importing the TOML would change, nothing changes.
	ImportPlan(ctx context.Context, data []byte) ([]config.ImportChange, error)
	// Import applies the plan as one library operation (`mangal library undo` reverts it).
	Import(ctx context.Context, changes []config.ImportChange) (opID int64, err error)
}

// ConfigChange is a change of a database key: Old and New as stored (JSON), nil when it
// was unset (the default), masked for a secret.
type ConfigChange struct {
	ID  int64     `json:"id"`
	Key string    `json:"key"`
	Old *string   `json:"old"`
	New *string   `json:"new"`
	Who string    `json:"who"`
	At  time.Time `json:"at"`
}

// ConfigEntry is a config key.
type ConfigEntry struct {
	Key string `json:"key"`
	// Value and Default are as in the file, masked for a secret.
	Value       any    `json:"value"`
	Default     any    `json:"default"`
	Description string `json:"description"`
	// Kind is the value's type: string, bool, int or map.
	Kind   string `json:"kind"`
	Secret bool   `json:"secret,omitempty"`
	// Values are an enum's accepted values.
	Values []string `json:"values,omitempty"`
	// Env is the environment variable that sets it for this run, "" when it isn't set.
	Env string `json:"env,omitempty"`
	// Stored is where the value is kept: "file" (mangal.toml), "db" (the data database) or
	// "user" (the data database, each user's own: the value is the ctx's user's, HistoryUser).
	Stored string `json:"stored"`
	// Source is where the value comes from in this process: a flag, the environment, the
	// stored value or the default.
	Source config.Source `json:"source"`
	// Provider is the provider of a provider's setting (providers.<id>.<key>).
	Provider string `json:"provider,omitempty"`
	// Applies is when a change applies in a running mangal: now, reload (the providers
	// load again) or restart.
	Applies string `json:"applies"`
	// Restart is true when the stored value changed since this process started, and it
	// uses the old one until it restarts.
	Restart bool `json:"restart,omitempty"`
	// Risky keys weaken access when changed: only an admin sees them over HTTP.
	Risky bool `json:"risky,omitempty"`
	// Machine keys are set only on their machine, never over HTTP (config.MachineOnly).
	Machine bool `json:"machine,omitempty"`
	// Side is "client" for a key each machine keeps (a frontend on a server uses its own),
	// else "server".
	Side string `json:"side"`
	// ProviderIDs is true for a list of provider ids (comma separated), e.g. providers.disabled.
	ProviderIDs bool `json:"provider_ids,omitempty"`
	// Order is the key's place as mangal declares its settings (config.Order).
	Order int `json:"order"`
}

// WithWho says who changes the config (in the settings' history) or the library (the
// journal's origin), e.g. the API's user.
func WithWho(ctx context.Context, who string) context.Context { return config.WithWho(ctx, who) }

func whoOf(ctx context.Context) string { return config.WhoOf(ctx) }

var providersOnce sync.Once

// LoadProviderSettings registers the installed providers' settings as keys, once, when
// nothing loaded the providers yet.
func LoadProviderSettings() {
	providersOnce.Do(func() {
		if config.ProvidersRegistered() {
			return
		}
		if _, err := manager.Loaders(); err != nil {
			log.Warn("load the providers' settings: %s", err)
		}
	})
}

// NewConfig is mangal's config, without the rest of the services (no storage).
func NewConfig() Config { return localConfig{} }

type localConfig struct {
	// core is whose databases, Default when nil
	core *Core
}

func (l localConfig) of() (*Core, error) {
	if l.core != nil {
		return l.core, nil
	}
	return Default()
}

// settings are the settings in the core's databases.
func (l localConfig) settings() (storage.Settings, error) {
	c, err := l.of()
	if err != nil {
		return storage.Settings{}, err
	}
	return cache.SettingsOf(c.env.Storage), nil
}

var configKinds = map[config.Kind]string{config.KindString: "string", config.KindBool: "bool", config.KindInt: "int", config.KindMap: "map", config.KindList: "list"}

func configEntry(key string) (ConfigEntry, error) {
	if !config.Exists(key) {
		return ConfigEntry{}, &NotFoundError{What: fmt.Sprintf("no config key %q", key)}
	}
	value, err := config.Get(key)
	if err != nil {
		return ConfigEntry{}, err
	}
	def, _ := config.Default(key)
	description, _ := config.Description(key)
	e := ConfigEntry{Key: key, Value: config.Masked(key, value), Default: config.Masked(key, def), Description: description,
		Kind: configKinds[config.KindOf(key)], Secret: config.IsSecret(key), Values: config.Values(key),
		Stored: string(config.StoredIn(key)), Source: config.SourceOf(key), Provider: config.ProviderOf(key),
		Applies: config.Applies(key), Restart: slices.Contains(config.RestartNeeded(), key), Risky: config.IsRisky(key), Machine: config.MachineOnly(key), Side: config.Side(key),
		ProviderIDs: config.ProviderIDs(key), Order: config.Order(key)}
	if name, set := config.EnvVar(key); set {
		e.Env = name
	}
	return e, nil
}

// ClientConfig are this mangal's own keys, for a frontend on a server: the providers' settings
// aren't among them, nothing loads.
func ClientConfig() []ConfigEntry {
	var entries []ConfigEntry
	for _, key := range config.ListedKeys() {
		if config.Side(key) != config.SideClient {
			continue
		}
		if e, err := configEntry(key); err == nil {
			entries = append(entries, e)
		}
	}
	return entries
}

// OwnConfig is this machine's own keys (config.Side client and both), for a frontend on a
// server: they're all List has, Get and Set know, and nothing loads (the providers'
// settings are the server's); the rest is NewConfig's.
func OwnConfig() Config { return ownConfig{} }

type ownConfig struct{ localConfig }

func ownKey(key string) error {
	if config.Side(key) == config.SideServer {
		return &NotFoundError{What: fmt.Sprintf("%q isn't this machine's config key: it's the server's", key)}
	}
	return nil
}

func (ownConfig) List(context.Context) ([]ConfigEntry, error) {
	var entries []ConfigEntry
	for _, key := range config.ListedKeys() {
		if ownKey(key) != nil {
			continue
		}
		e, err := configEntry(key)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func (ownConfig) Get(_ context.Context, key string) (ConfigEntry, error) {
	if err := ownKey(key); err != nil {
		return ConfigEntry{}, err
	}
	return configEntry(key)
}

func (ownConfig) Set(ctx context.Context, key string, value any) (ConfigEntry, error) {
	if err := ownKey(key); err != nil {
		return ConfigEntry{}, err
	}
	return setKey(ctx, key, value)
}

func (l localConfig) List(ctx context.Context) ([]ConfigEntry, error) {
	LoadProviderSettings()
	keys := config.ListedKeys()
	entries := make([]ConfigEntry, 0, len(keys)+len(config.UserSettings))
	for _, key := range keys {
		e, err := configEntry(key)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	for _, s := range config.UserSettings {
		e, err := l.userEntry(ctx, s)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b ConfigEntry) int { return strings.Compare(a.Key, b.Key) })
	return entries, nil
}

func (l localConfig) Get(ctx context.Context, key string) (ConfigEntry, error) {
	if s, ok := config.UserSettingOf(key); ok {
		return l.userEntry(ctx, s)
	}
	LoadProviderSettings()
	return configEntry(key)
}

func (l localConfig) Set(ctx context.Context, key string, value any) (ConfigEntry, error) {
	if s, ok := config.UserSettingOf(key); ok {
		return l.setUserKey(ctx, s, value)
	}
	LoadProviderSettings()
	if key == config.Download.Process.Profile.Key {
		if err := l.checkDefaultProfile(value); err != nil {
			return ConfigEntry{}, err
		}
	}
	entry, err := setKey(ctx, key, value)
	if err == nil && (strings.HasPrefix(key, "tools.") || key == config.Download.Process.Upscale.Key || key == config.Download.Process.Profile.Key) {
		if strings.HasPrefix(key, "tools.") {
			CheckUpscalers()
		}
		if c, err := l.of(); err == nil {
			c.SyncUpscalerWatches()
		}
	}
	return entry, err
}

// checkDefaultProfile refuses a default processing profile (download.process.profile)
// that isn't a global one: the default is everyone's.
func (l localConfig) checkDefaultProfile(value any) error {
	raw, err := config.Parse(config.Download.Process.Profile.Key, value)
	if err != nil {
		// setKey says why
		return nil
	}
	id, _ := raw.(int64)
	if id == 0 {
		return nil
	}
	c, err := l.of()
	if err != nil {
		return err
	}
	p, err := c.env.Storage.Profiles().Get(id)
	if err != nil || p.User != "" {
		return invalid("%s %d: not a global processing profile (mangal library processing profile ls)", config.Download.Process.Profile.Key, id)
	}
	return nil
}

// userEntry is the ctx's user's value of the user setting.
func (l localConfig) userEntry(ctx context.Context, s config.UserSetting) (ConfigEntry, error) {
	c, err := l.of()
	if err != nil {
		return ConfigEntry{}, err
	}
	value, set, err := client.UserSettingOf(c.env.Storage, HistoryUser(ctx), s)
	if err != nil {
		return ConfigEntry{}, err
	}
	kind := "bool"
	if _, text := s.Default.(string); text {
		kind = "string"
	}
	e := ConfigEntry{Key: s.Key, Value: value, Default: s.Default, Description: s.Description, Kind: kind,
		Stored: config.StoredUser, Source: config.Source{Kind: "default"}, Applies: "now", Side: config.SideServer,
		Order: config.Order(s.Key)}
	if set {
		e.Source.Kind = config.StoredUser
	}
	return e, nil
}

// setUserKey sets the ctx's user's value of the user setting.
func (l localConfig) setUserKey(ctx context.Context, s config.UserSetting, value any) (ConfigEntry, error) {
	v, err := userValue(s, value)
	if err != nil {
		return ConfigEntry{}, err
	}
	c, err := l.of()
	if err != nil {
		return ConfigEntry{}, err
	}
	if err := SetUserSetting(c.env.Storage, HistoryUser(ctx), s, v); err != nil {
		return ConfigEntry{}, err
	}
	return l.userEntry(ctx, s)
}

// userValue is the value for the user setting, of its default's type and checked.
func userValue(s config.UserSetting, value any) (any, error) {
	text, isText := value.(string)
	if _, ok := s.Default.(string); ok {
		if !isText {
			return nil, invalid("%s: %v isn't text", s.Key, value)
		}
		text = strings.TrimSpace(text)
		if s.Check != nil {
			if err := s.Check(text); err != nil {
				return nil, invalid("%s: %s", s.Key, err)
			}
		}
		return text, nil
	}
	v, ok := value.(bool)
	if isText {
		var err error
		if v, err = strconv.ParseBool(strings.TrimSpace(text)); err == nil {
			ok = true
		}
	}
	if !ok {
		return nil, invalid("%s: %v isn't true or false", s.Key, value)
	}
	return v, nil
}

func setKey(ctx context.Context, key string, value any) (ConfigEntry, error) {
	// one way to change them: the connections (each frontend has its own)
	switch key {
	case config.Connection.Key:
		return ConfigEntry{}, invalid("the connection is picked among the connections, it isn't set here")
	case config.Connections.Key:
		return ConfigEntry{}, invalid("the connections are added, renamed and removed as connections, they aren't set here")
	}
	if !config.Exists(key) {
		return ConfigEntry{}, &NotFoundError{What: fmt.Sprintf("no config key %q", key)}
	}
	raw, err := config.Parse(key, value)
	if err != nil {
		return ConfigEntry{}, invalid("%s", err)
	}
	if err := config.CheckServeURL(key, raw); err != nil {
		return ConfigEntry{}, invalid("%s", err)
	}
	if config.StoredIn(key) == config.StoredFile {
		if err := config.CreateFile(); err != nil {
			return ConfigEntry{}, err
		}
	}
	if err := config.WriteKeyBy(key, raw, whoOf(ctx)); err != nil {
		return ConfigEntry{}, err
	}
	return configEntry(key)
}

func (l localConfig) History(_ context.Context, key string, limit int) ([]ConfigChange, error) {
	s, err := l.settings()
	if err != nil {
		return nil, err
	}
	changes, err := s.History(key, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ConfigChange, len(changes))
	for i, c := range changes {
		out[i] = ConfigChange{ID: c.ID, Key: c.Key, Old: c.Old, New: c.New, Who: c.Who, At: c.At}
	}
	return out, nil
}

func (l localConfig) Undo(ctx context.Context, id int64) (ConfigEntry, error) {
	LoadProviderSettings()
	s, err := l.settings()
	if err != nil {
		return ConfigEntry{}, err
	}
	change, ok, err := s.Change(id)
	if err != nil {
		return ConfigEntry{}, err
	}
	if !ok {
		return ConfigEntry{}, &NotFoundError{What: fmt.Sprintf("no settings change %d", id)}
	}
	if !config.Exists(change.Key) {
		return ConfigEntry{}, &NotFoundError{What: fmt.Sprintf("no config key %q (its provider isn't installed?)", change.Key)}
	}
	if config.IsSecret(change.Key) {
		return ConfigEntry{}, invalid("%s is a secret, its history doesn't keep the value: set it again", change.Key)
	}
	current, err := config.FileValue(change.Key)
	if err != nil {
		return ConfigEntry{}, err
	}
	now, err := config.StoredText(change.Key, current)
	if err != nil {
		return ConfigEntry{}, err
	}
	if !sameText(now, change.New) {
		return ConfigEntry{}, invalid("%s changed after change %d, undo the later changes first", change.Key, id)
	}
	var old any
	if change.Old == nil {
		old, _ = config.Default(change.Key)
	} else if err := json.Unmarshal([]byte(*change.Old), &old); err != nil {
		return ConfigEntry{}, fmt.Errorf("settings change %d: %w", id, err)
	}
	if raw, err := config.Parse(change.Key, old); err == nil {
		if err := config.CheckServeURL(change.Key, raw); err != nil {
			return ConfigEntry{}, invalid("%s", err)
		}
	}
	if err := config.WriteKeyBy(change.Key, old, fmt.Sprintf("%s (undo of change %d)", whoOf(ctx), id)); err != nil {
		return ConfigEntry{}, err
	}
	return configEntry(change.Key)
}

// sameText compares two stored values, JSON compacted.
func sameText(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	var va, vb any
	if json.Unmarshal([]byte(*a), &va) != nil || json.Unmarshal([]byte(*b), &vb) != nil {
		return *a == *b
	}
	ja, _ := json.Marshal(va)
	jb, _ := json.Marshal(vb)
	return string(ja) == string(jb)
}

func (localConfig) Export(context.Context) ([]byte, error) {
	LoadProviderSettings()
	return config.Export()
}

func (localConfig) ImportPlan(_ context.Context, data []byte) ([]config.ImportChange, error) {
	LoadProviderSettings()
	changes, err := config.ImportPlan(data)
	if err != nil {
		return nil, invalid("%s", err)
	}
	return changes, nil
}

func (l localConfig) Import(ctx context.Context, changes []config.ImportChange) (int64, error) {
	if len(changes) == 0 {
		return 0, nil
	}
	s, err := l.settings()
	if err != nil {
		return 0, err
	}
	c, err := l.of()
	if err != nil {
		return 0, err
	}
	ops := c.ops
	values := make(map[string]*string, len(changes))
	for _, c := range changes {
		if config.IsAlias(c.Key) {
			// an old per-provider table: each provider's settings
			rows, err := config.AliasRows(c.Key, c.New)
			if err != nil {
				return 0, invalid("%s", err)
			}
			maps.Copy(values, rows)
			continue
		}
		text, err := config.StoredText(c.Key, c.New)
		if err != nil {
			return 0, invalid("%s", err)
		}
		values[c.Key] = text
	}
	keys := slices.Sorted(maps.Keys(values))
	sum := Text{"journal.summary.settings_import", map[string]string{"n": strconv.Itoa(len(keys)), "keys": strings.Join(keys, ", ")}}
	info, err := ops.RunText(ctx, "settings", sum.String(), sum, func(library.Journal) error {
		return s.Apply(values, config.IsSecret, whoOf(ctx)+" (import)")
	})
	if err != nil {
		return info.ID, fmt.Errorf("import the settings: %w", err)
	}
	config.Refresh()
	return info.ID, nil
}

// uiPrefKey is a frontend preference's key: short, lowercase, dots and dashes.
var uiPrefKey = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// maxUIPref bounds a stored preference (a table's columns are a few hundred bytes).
const maxUIPref = 16 << 10

// UIPref is the ctx's user's preference of a frontend (the web UI's columns of a table), as
// JSON; nil when unset.
func UIPref(ctx context.Context, key string) (json.RawMessage, error) {
	if !uiPrefKey.MatchString(key) {
		return nil, invalid("%q isn't a preference key", key)
	}
	c, err := Default()
	if err != nil {
		return nil, err
	}
	value, ok, err := uiPref(c.env.Storage, HistoryUser(ctx), key)
	if err != nil || !ok {
		return nil, err
	}
	return json.RawMessage(value), nil
}

// SetUIPref sets the ctx's user's preference of a frontend to value (JSON); null unsets it.
func SetUIPref(ctx context.Context, key string, value json.RawMessage) error {
	switch {
	case !uiPrefKey.MatchString(key):
		return invalid("%q isn't a preference key", key)
	case len(value) > maxUIPref:
		return invalid("%s: over %d bytes", key, maxUIPref)
	case !json.Valid(value):
		return invalid("%s: not JSON", key)
	}
	var text *string
	if string(value) != "null" {
		text = new(string(value))
	}
	c, err := Default()
	if err != nil {
		return err
	}
	return setUIPref(c.env.Storage, HistoryUser(ctx), key, text)
}
