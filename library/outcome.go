package library

import (
	"errors"
	"github.com/luevano/mangal/v5/i18n"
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
func (o Outcome) Lines() []string { return i18n.Strings(o.Texts()) }

// Texts are Lines as messages of the dictionary.
func (o Outcome) Texts() []i18n.Msg {
	var out []i18n.Msg
	for _, r := range o.Reasons {
		out = append(out, o.reasonText(r, "plan.line.outcome.reason", "plan.line.outcome.reason_key"))
	}
	return out
}

// reasonText is the reason as the message code, keyed with the reason's setting: the
// reason itself is its arg reason.
func (o Outcome) reasonText(r Reason, code, keyed string) i18n.Msg {
	var reason i18n.Msg
	switch r.Code {
	case ReasonProviderDir:
		reason = msg("plan.line.outcome.provider_dir", "dir", o.ProviderDir)
	case ReasonProviderName:
		reason = msg("plan.line.outcome.provider_name")
	case ReasonNoProviderDir:
		reason = msg("plan.line.outcome.no_provider_dir")
	case ReasonNameMetadata:
		reason = msg("plan.line.outcome.name_metadata")
		if o.Metadata != nil {
			reason = msg("plan.line.outcome.name_metadata_id", "site", string(o.Metadata.Code), "site_id", o.Metadata.Raw)
		}
	case ReasonNameFallback:
		reason = msg("plan.line.outcome.name_fallback")
	case ReasonSourceOnly:
		reason = msg("plan.line.outcome.source_only")
	case ReasonExtraSource:
		reason = msg("plan.line.outcome.extra_source")
	}
	if r.Key != "" {
		code = keyed
	}
	if reason.Code == "" {
		return msg(code, "reason", r.Code, "key", r.Key)
	}
	return nest(code, "reason", reason, "key", r.Key)
}
