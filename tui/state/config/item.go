package config

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/list"
	"github.com/charmbracelet/x/ansi"
	mconfig "github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
)

var _ list.DefaultItem = item{}

// sections in the order shown, the others after them by name.
var sections = []string{"download", "read", "providers", "metadata", "notification", "watch", "health", "jobs", "tools", "serve", "connection", "connections", "remote", "script", "web", "tui", "display", "cache", "data", "log", "auth", "icons", "theme", "cli"}

// summaries say what each section holds, on the section list.
var summaries = map[string]string{
	"download":     i18n.T("tui.config.section.download", nil),
	"read":         i18n.T("tui.config.section.read", nil),
	"providers":    i18n.T("tui.config.section.providers", nil),
	"metadata":     i18n.T("tui.config.section.metadata", nil),
	"notification": i18n.T("tui.config.section.notification", nil),
	"watch":        i18n.T("tui.config.section.watch", nil),
	"health":       i18n.T("tui.config.section.health", nil),
	"jobs":         i18n.T("tui.config.section.jobs", nil),
	"tools":        i18n.T("tui.config.section.tools", nil),
	"serve":        i18n.T("tui.config.section.serve", nil),
	"connection":   i18n.T("tui.config.section.connection", nil),
	"connections":  i18n.T("tui.config.section.connections", nil),
	"remote":       i18n.T("tui.config.section.remote", nil),
	"script":       i18n.T("tui.config.section.script", nil),
	"web":          i18n.T("tui.config.section.web", nil),
	"tui":          i18n.T("tui.config.section.tui", nil),
	"display":      i18n.T("tui.config.section.display", nil),
	"cache":        i18n.T("tui.config.section.cache", nil),
	"data":         i18n.T("tui.config.section.data", nil),
	"log":          i18n.T("tui.config.section.log", nil),
	"auth":         i18n.T("tui.config.section.auth", nil),
	"icons":        i18n.T("tui.config.section.icons", nil),
	"theme":        i18n.T("tui.config.section.theme", nil),
	"cli":          i18n.T("tui.config.section.cli", nil),
}

// item is a config key. Under its section's header it's indented, without the section prefix.
type item struct {
	key    string
	prefix string
	// group says whose it is on a server: "this mangal" or the server's name, "" on local
	group string
	// e is the key as its config has it, server is true for the server's on a remote
	e      core.ConfigEntry
	server bool
}

func (i item) section() string {
	if i.group != "" {
		return i.group + ": " + i.baseSection()
	}
	return i.baseSection()
}

// baseSection is the section without the group.
func (i item) baseSection() string {
	if i.e.Provider != "" {
		return "providers." + i.e.Provider
	}
	return sectionOf(i.key)
}

// fromJSON is a whole JSON number as an int, as this machine's keys have it (a server's
// come as JSON).
func fromJSON(v any) any {
	if f, ok := v.(float64); ok && f == math.Trunc(f) && math.Abs(f) < math.MaxInt32 {
		return int(f)
	}
	return v
}

// kinds are the API's kinds of a key.
var kinds = map[string]mconfig.Kind{"string": mconfig.KindString, "bool": mconfig.KindBool, "int": mconfig.KindInt, "map": mconfig.KindMap, "list": mconfig.KindList}

// The key's value, default, description, kind, values and secrecy, as its config says.
func (i item) raw() (any, error) { return fromJSON(i.e.Value), nil }
func (i item) def() any          { return fromJSON(i.e.Default) }
func (i item) description() string {
	return i.e.Description
}
func (i item) kind() mconfig.Kind { return kinds[i.e.Kind] }
func (i item) values() []string   { return i.e.Values }
func (i item) secret() bool       { return i.e.Secret }

// sectionOf is the key's section: its first part, or providers.<id> for a provider's
// setting.
func sectionOf(key string) string {
	if id := mconfig.ProviderOf(key); id != "" {
		return "providers." + id
	}
	section, _, _ := strings.Cut(key, ".")
	return section
}

// FilterValue implements list.Item.
func (i item) FilterValue() string { return i.key }

// ItemKey keeps the row selected across a refresh.
func (i item) ItemKey() string { return rowID(i) }

// Title implements list.DefaultItem. It's plain text: the list underlines the filter
// matches by their position in the key.
func (i item) Title() string {
	title := i.key
	if i.prefix != "" {
		title = "  " + strings.TrimPrefix(i.key, i.prefix)
	}
	title += " = " + i.displayValue()
	if i.isDefault() {
		title += "  " + i18n.T("tui.config.default_mark", nil)
	}
	if i.e.Stored == mconfig.StoredUser {
		title += "  " + i18n.T("tui.config.user_mark", nil)
	}
	switch {
	case i.e.Env != "" && i.server:
		title += "  " + i18n.T("tui.config.from_env_server", map[string]string{"env": i.e.Env})
	case i.e.Env != "":
		title += "  " + i18n.T("tui.config.from_env", map[string]string{"env": i.e.Env})
	}
	return title
}

// Description implements list.DefaultItem.
func (i item) Description() string {
	description := i.description()
	if i.prefix != "" {
		description = "  " + description
	}
	return description
}

// sectionItem is a section's header, its keys listed under it when expanded.
type sectionItem struct {
	name     string
	items    []item
	expanded bool
}

// FilterValue implements list.Item.
func (i sectionItem) FilterValue() string { return i.name }

// ItemKey keeps the row selected across a refresh.
func (i sectionItem) ItemKey() string { return rowID(i) }

// Title implements list.DefaultItem.
func (i sectionItem) Title() string {
	arrow := "▸ "
	if i.expanded {
		arrow = "▾ "
	}
	changed := 0
	for _, key := range i.items {
		if !key.isDefault() {
			changed++
		}
	}
	if changed > 0 {
		return arrow + i.name + "  " + i18n.N("tui.config.section_keys_changed", len(i.items), map[string]string{"changed": strconv.Itoa(changed)})
	}
	return arrow + i.name + "  " + i18n.N("tui.config.section_keys", len(i.items), nil)
}

// Description implements list.DefaultItem.
func (i sectionItem) Description() string {
	name := i.name
	if n := len(i.items); n > 0 {
		name = i.items[0].baseSection()
	}
	if id, ok := strings.CutPrefix(name, "providers."); ok {
		return i18n.T("tui.config.provider_section", map[string]string{"provider": id})
	}
	return summaries[name]
}

// sectionItems are the sections in order, with their keys.
func sectionItems(keys []string) []sectionItem { return sectionsOf(sortedItems(keys)) }

// sectionsOf are the sections of the sorted items.
func sectionsOf(items []item) []sectionItem {
	var sections []sectionItem
	for _, i := range items {
		if n := len(sections); n > 0 && sections[n-1].name == i.section() {
			sections[n-1].items = append(sections[n-1].items, i)
			continue
		}
		sections = append(sections, sectionItem{name: i.section(), items: []item{i}})
	}
	return sections
}

// sortedItems are the keys by section.
func sortedItems(keys []string) []item {
	items := make([]item, len(keys))
	for n, key := range keys {
		items[n] = item{key: key}
	}
	return sortItems(items)
}

// sortItems sorts the items by section.
func sortItems(items []item) []item {
	rank := func(i item) int {
		// a provider's section after the providers'
		top, _, _ := strings.Cut(i.baseSection(), ".")
		r := slices.Index(sections, top)
		if r < 0 {
			r = len(sections)
		}
		// on a server this mangal's first, then the server's
		if i.server {
			r += len(sections) + 1
		}
		return r
	}
	slices.SortStableFunc(items, func(a, b item) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		if d := strings.Compare(a.section(), b.section()); d != 0 {
			return d
		}
		return strings.Compare(a.key, b.key)
	})
	return items
}

const maxValueWidth = 50

// displayValue is the key's value as shown, secrets masked.
func (i item) displayValue() string {
	raw, err := i.raw()
	if err != nil {
		return i18n.T("tui.config.invalid", nil)
	}
	if i.secret() {
		if raw == "" {
			return `""`
		}
		return "••••••"
	}
	var s string
	switch v := raw.(type) {
	case map[string]any:
		if len(v) == 0 {
			return i18n.T("tui.config.none", nil)
		}
		ids := slices.Sorted(maps.Keys(v))
		s = fmt.Sprintf("%d: %s", len(ids), strings.Join(ids, ", "))
	case string:
		s = `"` + v + `"`
	default:
		s = fmt.Sprint(v)
	}
	return ansi.Truncate(s, maxValueWidth, "…")
}

func (i item) isDefault() bool {
	raw, err := i.raw()
	if err != nil {
		return false
	}
	def := i.def()
	if a, ok := raw.(string); ok {
		if b, ok := def.(string); ok && i.values() != nil {
			return strings.EqualFold(a, b)
		}
	}
	return reflect.DeepEqual(raw, def)
}
