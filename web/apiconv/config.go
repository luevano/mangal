package apiconv

import (
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Config is the config entry as the API answers it.
func Config(e core.ConfigEntry) apiv1.ConfigEntry {
	out := apiv1.ConfigEntry{Key: e.Key, Value: e.Value, Default: e.Default, Description: e.Description, Secret: e.Secret,
		Applies: apiv1.ConfigEntryApplies(e.Applies), Stored: apiv1.ConfigEntryStored(e.Stored),
		Source: apiv1.ConfigSource{Kind: apiv1.ConfigSourceKind(e.Source.Kind)}}
	if e.Side != "" {
		out.Side = new(apiv1.ConfigEntrySide(e.Side))
	}
	if e.Env != "" {
		out.Env = &e.Env
	}
	if e.Source.Name != "" {
		out.Source.Name = &e.Source.Name
	}
	if e.Provider != "" {
		out.Provider = &e.Provider
	}
	if e.Restart {
		out.Restart = new(true)
	}
	if e.Risky {
		out.Risky = new(true)
	}
	if e.Machine {
		out.Machine = new(true)
	}
	if e.ProviderIDs {
		out.ProviderIds = new(true)
	}
	if e.Kind != "" {
		out.Kind = new(apiv1.ConfigEntryKind(e.Kind))
	}
	if len(e.Values) > 0 {
		out.Values = &e.Values
	}
	out.Order = &e.Order
	return out
}

// ConfigOf is the API's config entry as core's.
func ConfigOf(e apiv1.ConfigEntry) core.ConfigEntry {
	out := core.ConfigEntry{Key: e.Key, Value: e.Value, Default: e.Default, Description: e.Description, Secret: e.Secret,
		Values: deref(e.Values), Env: deref(e.Env), Stored: string(e.Stored), Provider: deref(e.Provider),
		Source: config.Source{Kind: string(e.Source.Kind), Name: deref(e.Source.Name)}, Applies: string(e.Applies),
		Restart: deref(e.Restart), Risky: deref(e.Risky), Machine: deref(e.Machine), Side: config.Side(e.Key), ProviderIDs: deref(e.ProviderIds)}
	if e.Kind != nil {
		out.Kind = string(*e.Kind)
	}
	// an older server doesn't say: this mangal's own order of the key
	out.Order = config.Order(e.Key)
	if e.Order != nil {
		out.Order = *e.Order
	}
	// a server before API 1.1 doesn't say: this mangal's rule
	if e.Side != nil {
		out.Side = string(*e.Side)
	}
	return out
}
