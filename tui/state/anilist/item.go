package anilist

import (
	"fmt"

	"charm.land/bubbles/v2/list"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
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
	return "Untitled"
}

// Item implements list.Item.
func (i *item) Title() string {
	return i.FilterValue()
}

// Description implements list.Item.
func (i *item) Description() string {
	url := i.src.MangaURL(i.meta.ID().Raw)
	if i.bad {
		return fmt.Sprintf("%s · %s · bad match (%.0f%%)", i.src.Name, url, i.score*100)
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
		return i.src.Name + " (default)" + i.score()
	}
	return i.src.Name + " (backup)" + i.score()
}

// score is an automatic binding's match score (TODO: MANGA-114 ports the web's colours
// and Approve).
func (i *sourceItem) score() string {
	b := i.binding
	if b.Origin != storage.OriginAutomatic {
		return ""
	}
	if b.Approved {
		return fmt.Sprintf(" · %.0f%% match, approved", b.Score*100)
	}
	return fmt.Sprintf(" · %.0f%% match", b.Score*100)
}

// Description implements list.Item.
func (i *sourceItem) Description() string {
	switch {
	case i.binding == nil && i.matched != nil:
		return fmt.Sprintf("not bound · searched match: %s", i.matched)
	case i.binding == nil:
		return "not bound"
	case i.err != nil:
		return fmt.Sprintf("%s · %s", i.binding.ID, i.err)
	case i.meta == nil:
		return i.binding.ID
	}
	return fmt.Sprintf("%s · %s", i.meta, i.src.MangaURL(i.binding.ID))
}
