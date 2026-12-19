package anilist

import (
	"fmt"

	"charm.land/bubbles/v2/list"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
)

var (
	_ list.Item        = (*item)(nil)
	_ list.DefaultItem = (*item)(nil)
	_ list.DefaultItem = (*sourceItem)(nil)
)

// item is a search result.
type item struct {
	src  client.MetadataSource
	meta metadata.Metadata
	// bad is a match too unlike the search to be used automatically, it can still be picked
	bad   bool
	score float64
}

// FilterValue implements list.Item.
func (i *item) FilterValue() string {
	title := i.meta.String()
	if title != "" {
		return title
	}
	return i18n.T("tui.anilist.untitled", nil)
}

// Item implements list.Item.
func (i *item) Title() string {
	return i.FilterValue()
}

// Description implements list.Item.
func (i *item) Description() string {
	url := i.src.MangaURL(i.meta.ID().Raw)
	if i.bad {
		return i18n.T("tui.anilist.bad_match", map[string]string{"site": i.src.Name, "url": url, "score": fmt.Sprintf("%.0f", i.score*100)})
	}
	return i.src.Name + " · " + url
}

// ItemKey implements list.Keyed: sources share titles.
func (i *item) ItemKey() string { return string(i.src.Code) + "/" + i.meta.ID().Raw }

// sourceItem is a metadata source of the bindings screen with the manga's binding.
type sourceItem struct {
	src client.MetadataSource
	// binding is nil when it isn't bound
	binding *storage.Binding
	// meta is the bound manga's metadata, nil until loaded (or if it failed, then err)
	meta metadata.Metadata
	err  error
	// matched is the manga's metadata from this source when it isn't bound (searched)
	matched metadata.Metadata
}

// FilterValue implements list.Item.
func (i *sourceItem) FilterValue() string { return i.src.Name }

// Title implements list.Item.
func (i *sourceItem) Title() string {
	switch {
	case i.binding == nil:
		return i.src.Name
	case i.binding.Default:
		return i18n.T("tui.anilist.default", map[string]string{"site": i.src.Name}) + i.score()
	}
	return i18n.T("tui.anilist.backup", map[string]string{"site": i.src.Name}) + i.score()
}

// score is an automatic binding's match score (TODO: MANGA-114 ports the web's colours
// and Approve).
func (i *sourceItem) score() string {
	b := i.binding
	if b.Origin != storage.OriginAutomatic {
		return ""
	}
	if b.Approved {
		return " · " + i18n.T("tui.anilist.match_approved", map[string]string{"score": fmt.Sprintf("%.0f", b.Score*100)})
	}
	return " · " + i18n.T("tui.anilist.match", map[string]string{"score": fmt.Sprintf("%.0f", b.Score*100)})
}

// Description implements list.Item.
func (i *sourceItem) Description() string {
	switch {
	case i.binding == nil && i.matched != nil:
		return i18n.T("tui.anilist.not_bound_match", map[string]string{"match": fmt.Sprint(i.matched)})
	case i.binding == nil:
		return i18n.T("tui.anilist.not_bound", nil)
	case i.err != nil:
		return fmt.Sprintf("%s · %s", i.binding.ID, i.err)
	case i.meta == nil:
		return i.binding.ID
	}
	return fmt.Sprintf("%s · %s", i.meta, i.src.MangaURL(i.binding.ID))
}
