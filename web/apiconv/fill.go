package apiconv

import (
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// FillChapters are the fill chapters as the API answers them.
func FillChapters(chapters []core.FillChapter) []apiv1.FillChapter {
	out := make([]apiv1.FillChapter, len(chapters))
	for i, ch := range chapters {
		out[i] = apiv1.FillChapter{Number: ch.Number, Title: ch.Title}
		if ch.URL != "" {
			out[i].FromTitle, out[i].Url = new(ch.FromTitle), new(ch.URL)
		}
		if ch.FromPlain {
			out[i].FromPlain = &ch.FromPlain
		}
		if ch.OwnTitle != "" {
			out[i].OwnTitle = new(ch.OwnTitle)
		}
		if ch.Volume != 0 {
			out[i].Volume = new(ch.Volume)
		}
	}
	return out
}

// Listings are a plan's chapter lists as the API answers them, nil for none.
func Listings(list []client.Listing) *[]apiv1.Listing {
	if len(list) == 0 {
		return nil
	}
	out := make([]apiv1.Listing, len(list))
	for i, l := range list {
		out[i] = apiv1.Listing{Provider: l.Provider, At: l.At.UTC(), Cache: apiv1.ListingCache(l.Cache)}
		if !l.Until.IsZero() {
			out[i].Expires = new(l.Until.UTC())
		}
	}
	return &out
}

// FillChaptersOf are the API's fill chapters as core's.
func FillChaptersOf(list []apiv1.FillChapter) []core.FillChapter {
	out := make([]core.FillChapter, len(list))
	for i, ch := range list {
		out[i] = core.FillChapter{Number: ch.Number, Title: ch.Title, OwnTitle: deref(ch.OwnTitle), FromTitle: deref(ch.FromTitle), FromPlain: deref(ch.FromPlain), URL: deref(ch.Url), Volume: deref(ch.Volume)}
	}
	return out
}
