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
}

// BindingsOf are the bindings on the API, never nil.
func BindingsOf(bs []storage.Binding) []Binding {
	out := make([]Binding, 0, len(bs))
	for _, b := range bs {
		out = append(out, Binding(b))
	}
	return out
}

// StorageBindings are the API's bindings as storage has them.
func StorageBindings(bs []Binding) []storage.Binding {
	out := make([]storage.Binding, 0, len(bs))
	for _, b := range bs {
		out = append(out, storage.Binding(b))
	}
	return out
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
	out := LinkPick{Manga: p.Manga, Source: p.Source, AniList: p.AniList, Found: p.Found, Dismissed: p.Dismissed}
	if p.Candidates != nil {
		out.Candidates = make([]LinkCandidate, 0, len(p.Candidates))
	}
	for _, c := range p.Candidates {
		out.Candidates = append(out.Candidates, LinkCandidate(c))
	}
	return out
}

// Storage is the pick as storage has it.
func (p LinkPick) Storage() storage.LinkPick {
	out := storage.LinkPick{Manga: p.Manga, Source: p.Source, AniList: p.AniList, Found: p.Found, Dismissed: p.Dismissed}
	for _, c := range p.Candidates {
		out.Candidates = append(out.Candidates, storage.LinkCandidate(c))
	}
	return out
}
