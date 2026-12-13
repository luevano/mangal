package apiconv

import (
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Provider is the provider as the API answers it.
func Provider(info libmangal.ProviderInfo) apiv1.Provider {
	out := apiv1.Provider{Id: info.ID, Name: info.Name, Version: info.Version, Disabled: config.ProviderDisabled(info.ID)}
	if info.Description != "" {
		out.Description = &info.Description
	}
	if info.Website != "" {
		out.Website = &info.Website
		preferred := cmpOr(config.Providers.Mirrors.Get()[info.ID], info.Website)
		out.Preferred = &preferred
	}
	if info.Icon != "" {
		out.Icon = &info.Icon
	}
	if info.Traits.Hidden {
		out.Hidden = &info.Traits.Hidden
	}
	if len(info.Mirrors) != 0 {
		out.Mirrors = &info.Mirrors
	}
	if len(info.History) != 0 {
		out.History = &info.History
	}
	if len(info.Settings) != 0 {
		out.Settings = &info.Settings
	}
	if info.Traits != (libmangal.ProviderTraits{}) {
		out.Traits = &info.Traits
	}
	return out
}

// ProviderOf is the API's provider as libmangal's.
func ProviderOf(p apiv1.Provider) libmangal.ProviderInfo {
	out := libmangal.ProviderInfo{ID: p.Id, Name: p.Name, Version: p.Version, Description: deref(p.Description),
		Website: deref(p.Website), Icon: deref(p.Icon), Mirrors: deref(p.Mirrors),
		History: deref(p.History), Settings: deref(p.Settings), Traits: deref(p.Traits)}
	out.Traits.Hidden = out.Traits.Hidden || deref(p.Hidden)
	return out
}
