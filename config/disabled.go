package config

import "slices"

// ProviderDisabled is true for a provider in providers.disabled, read again when another
// process changed it (Current).
func ProviderDisabled(id string) bool {
	return slices.Contains(Providers.Disabled.Current(), id)
}

// WithProviderDisabled is providers.disabled with the provider added (disabled) or removed,
// the others' order kept.
func WithProviderDisabled(id string, disabled bool) []string {
	list := slices.DeleteFunc(slices.Clone(Providers.Disabled.Current()), func(s string) bool { return s == id })
	if disabled {
		list = append(list, id)
	}
	return list
}

// providerIDKeys are the list keys whose items are provider ids.
var providerIDKeys = []string{"providers.disabled"}

// ProviderIDs is true for a list key whose items are provider ids.
func ProviderIDs(key string) bool { return slices.Contains(providerIDKeys, key) }
