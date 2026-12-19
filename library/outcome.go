package library

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

// The settings an Outcome depends on (config keys, the config package's).
const (
	KeyProviderDirs      = "download.provider.create_dir"
	KeyProviderName      = "download.provider.name_template"
	KeyMangaName         = "download.manga.name_template"
	KeyMangaNameFallback = "download.manga.name_template_fallback"
)

// Reasons an Outcome gives for its folder and name, each with the setting it depends on.
const (
	// ReasonProviderDir: provider directories are on, the folder goes to the provider's
	// (Outcome.ProviderDir).
	ReasonProviderDir = "provider_dir"
	// ReasonProviderName: the provider directory's name comes from its template.
	ReasonProviderName = "provider_name"
	// ReasonNoProviderDir: provider directories are off, the folder stays in its parent.
	ReasonNoProviderDir = "no_provider_dir"
	// ReasonNameMetadata: the manga name template names it from Outcome.Metadata.
	ReasonNameMetadata = "name_metadata"
	// ReasonNameFallback: no metadata linked, the fallback template names it (the
	// provider's title by default).
	ReasonNameFallback = "name_fallback"
	// ReasonSourceOnly: a source-only move, the folder's name and the title stay.
	ReasonSourceOnly = "source_only"
	// ReasonExtraSource: another source of a library manga, nothing moves: its downloads
	// go to that manga's folder.
	ReasonExtraSource = "extra_source"
)

// Reason is why an Outcome is what it is: Code (Reason*) and the setting it depends on
// (Key*, "" for none).
type Reason struct {
	Code string `json:"code"`
	Key  string `json:"key,omitempty"`
}

// Outcome is what a provider's manga gives a library manga when it becomes its source:
// the folder the settings give (its provider directory, the name the templates give) and
// the title, with the reasons. One for every way a provider becomes a manga's source
// (a move, an add, health's Sources fix), so they all say the same.
type Outcome struct {
	// Dir is the folder, Title the library title.
	Dir   string `json:"dir"`
	Title string `json:"title"`
	// ProviderDir is the provider directory's name, "" with provider directories off.
	ProviderDir string `json:"provider_dir,omitempty"`
	// Metadata is the metadata naming the folder, nil when the fallback names it.
	Metadata *metadata.ID `json:"metadata,omitempty"`
	Reasons  []Reason     `json:"reasons"`
}

// ExtraSource is the outcome of adding a manga as another source of the library manga in
// dir titled title: nothing moves.
func ExtraSource(dir, title string) Outcome {
	return Outcome{Dir: dir, Title: title, Reasons: []Reason{{Code: ReasonExtraSource}}}
}

// Outcome is the folder and title the provider's manga gives a library manga as its
// source: in the provider's directory (or parent, with them off) under the name the
// manga name template gives from meta (nil or invalid: the fallback template's).
func (m Mover) Outcome(provider libmangal.ProviderInfo, manga mangadata.MangaInfo, meta metadata.Metadata, parent string) (Outcome, error) {
	o, err := m.outcomeParent(provider, parent)
	if err != nil {
		return o, err
	}
	o.Title = manga.Title
	if metadata.Validate(meta) == nil {
		id := meta.ID()
		o.Metadata = &id
		o.Reasons = append(o.Reasons, Reason{Code: ReasonNameMetadata, Key: KeyMangaName})
	} else {
		meta = nil
		o.Reasons = append(o.Reasons, Reason{Code: ReasonNameFallback, Key: KeyMangaNameFallback})
	}
	name := m.MangaName(libmangal.NameInput{Provider: provider, Manga: manga, Metadata: meta})
	if strings.TrimSpace(name) == "" {
		return o, errors.New("the manga name template gives an empty name")
	}
	o.Dir = filepath.Join(o.Dir, name)
	return o, nil
}

// outcomeParent is an Outcome whose Dir is the directory the folder goes in.
func (m Mover) outcomeParent(provider libmangal.ProviderInfo, parent string) (Outcome, error) {
	if !m.ProviderDirs {
		return Outcome{Dir: parent, Reasons: []Reason{{Code: ReasonNoProviderDir, Key: KeyProviderDirs}}}, nil
	}
	dir, err := m.providerDir(provider)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Dir: dir, ProviderDir: filepath.Base(dir), Reasons: []Reason{
		{Code: ReasonProviderDir, Key: KeyProviderDirs}, {Code: ReasonProviderName, Key: KeyProviderName},
	}}, nil
}

// Lines say why, for the CLI: one per reason.
func (o Outcome) Lines() []string {
	var lines []string
	for _, r := range o.Reasons {
		var line string
		switch r.Code {
		case ReasonProviderDir:
			line = "in the provider's directory " + o.ProviderDir
		case ReasonProviderName:
			line = "the provider directory's name from its template"
		case ReasonNoProviderDir:
			line = "no provider directories: the folder stays in its directory"
		case ReasonNameMetadata:
			line = "the name from the metadata"
			if o.Metadata != nil {
				line += fmt.Sprintf(" (%s %s)", o.Metadata.Code, o.Metadata.Raw)
			}
		case ReasonNameFallback:
			line = "no metadata linked: the name from the fallback template (the provider's title)"
		case ReasonSourceOnly:
			line = "source only: the folder's name and the title stay"
		case ReasonExtraSource:
			line = "another source: nothing moves, its downloads go to this folder"
		default:
			line = r.Code
		}
		if r.Key != "" {
			line += " (" + r.Key + ")"
		}
		lines = append(lines, line)
	}
	return lines
}
