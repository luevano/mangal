package core

import (
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

// The API's metadata bindings and link picks (MANGA-122 F9): core owns their JSON, the
// storage structs can change without changing the API.

// Binding is a manga's metadata binding on the API (storage.Binding).
type Binding struct {
	Provider string          `json:"provider,omitempty"`
	MangaID  string          `json:"manga_id,omitempty"`
	Source   metadata.IDCode `json:"source"`
	ID       string          `json:"id"`
	Default  bool            `json:"default"`
	Primary  bool            `json:"primary,omitempty"`
	Updated  time.Time       `json:"updated,omitzero"`
	// Origin is picked (a person's), provided (the provider's id) or automatic (a search's
	// best match, its Score from 0 to 1); Approved is an automatic one a person said is right.
	Origin   string  `json:"origin,omitempty"`
	Score    float64 `json:"score,omitempty"`
	Approved bool    `json:"approved,omitempty"`
}

// bindingOf is the storage binding on the API.
func bindingOf(b storage.Binding) Binding {
	return Binding{Provider: b.Provider, MangaID: b.MangaID, Source: b.Source, ID: b.ID, Default: b.Default, Primary: b.Primary,
		Updated: b.Updated, Origin: string(b.Origin), Score: b.Score, Approved: b.Approved}
}

// BindingsOf are the bindings on the API, never nil.
func BindingsOf(bs []storage.Binding) []Binding {
	return append([]Binding{}, convertSlice(bs, bindingOf)...)
}

// StorageBindings are the API's bindings as storage has them.
func StorageBindings(bs []Binding) []storage.Binding {
	return convertSlice(bs, func(b Binding) storage.Binding {
		return storage.Binding{Provider: b.Provider, MangaID: b.MangaID, Source: b.Source, ID: b.ID, Default: b.Default, Primary: b.Primary,
			Updated: b.Updated, Origin: storage.BindingOrigin(b.Origin), Score: b.Score, Approved: b.Approved}
	})
}

// LinkPick is a link of a library manga to pick on the API (storage.LinkPick).
type LinkPick struct {
	Manga      int64           `json:"manga"`
	Source     metadata.IDCode `json:"source"`
	AniList    string          `json:"anilist,omitempty"`
	Candidates []LinkCandidate `json:"candidates"`
	Found      time.Time       `json:"found"`
	Dismissed  bool            `json:"dismissed,omitempty"`
}

// LinkCandidate is one of a LinkPick's ids (storage.LinkCandidate).
type LinkCandidate struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	Title    string `json:"title,omitempty"`
	Chapters int    `json:"chapters,omitempty"`
	Language string `json:"language,omitempty"`
	Hint     string `json:"hint,omitempty"`
}

// LinkPickOf is the pick on the API.
func LinkPickOf(p storage.LinkPick) LinkPick {
	return LinkPick{Manga: p.Manga, Source: p.Source, AniList: p.AniList, Found: p.Found, Dismissed: p.Dismissed,
		Candidates: convertSlice(p.Candidates, func(c storage.LinkCandidate) LinkCandidate { return LinkCandidate(c) })}
}

// Storage is the pick as storage has it.
func (p LinkPick) Storage() storage.LinkPick {
	return storage.LinkPick{Manga: p.Manga, Source: p.Source, AniList: p.AniList, Found: p.Found, Dismissed: p.Dismissed,
		Candidates: convertSlice(p.Candidates, func(c LinkCandidate) storage.LinkCandidate { return storage.LinkCandidate(c) })}
}
