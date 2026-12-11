package apiconv

import (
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
	}
	return out
}

// FillChaptersOf are the API's fill chapters as core's.
func FillChaptersOf(list []apiv1.FillChapter) []core.FillChapter {
	out := make([]core.FillChapter, len(list))
	for i, ch := range list {
		out[i] = core.FillChapter{Number: ch.Number, Title: ch.Title, FromTitle: deref(ch.FromTitle), URL: deref(ch.Url)}
	}
	return out
}
