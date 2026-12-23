package library

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
)

// OldSite is the name of the provider's old site (a History website) the hosts are of, ""
// when one is its current site's or none is known.
func OldSite(info libmangal.ProviderInfo, hosts ...string) string {
	if slices.Contains(hosts, SiteHost(info.Website)) {
		return ""
	}
	for _, alias := range info.History {
		if host := SiteHost(alias.Website); host != "" && slices.Contains(hosts, host) {
			return cmp.Or(alias.Name, alias.ID)
		}
	}
	return ""
}

// SiteHost is the URL's host, lowercase and without "www.", "" when it has none.
func SiteHost(site string) string {
	u, err := url.Parse(site)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Host), "www.")
}
