package library

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// LinkSources are the metadata sources a library manga links to, by priority.
var LinkSources = []metadata.IDCode{metadata.IDCodeAnilist, metadata.IDCodeKitsu, metadata.IDCodeMyAnimeList, metadata.IDCodeMangaUpdates}

// Links are metadata ids by source; "" is none (removes it in a change).
type Links map[metadata.IDCode]string

// LinkSource is what tells a library manga's id of a metadata source.
type LinkSource struct {
	Code metadata.IDCode
	// Library are the manga's own ids of the source (metadata_ids, which only grew before
	// links replaced them, so there may be several).
	Library []string
	// Bindings are its sources' bindings of the source, the current source's first.
	Bindings []storage.Binding
	// Marker is the folder's .libmangal.json id, Tag the folder name's ("[alid-N]").
	Marker, Tag string
}

// Current is the id the manga has in the database: its current source's binding, else its
// own (the last added). The .libmangal.json and the folder tag are exports of it, read back
// only when a scan adopts a folder (Scanner.readIDs): they're Suggested, not Current.
func (s LinkSource) Current() string {
	switch {
	case len(s.Bindings) != 0:
		return s.Bindings[0].ID
	case len(s.Library) != 0:
		return s.Library[len(s.Library)-1]
	}
	return ""
}

// Linked is true when a bind (or a download) set it: a binding or its own id.
func (s LinkSource) Linked() bool { return len(s.Bindings) != 0 || len(s.Library) != 0 }

// Suggested is the folder's id (tag, then .libmangal.json) when nothing links it or it
// differs, empty otherwise.
func (s LinkSource) Suggested() string {
	cur := s.Current()
	for _, id := range []string{s.Tag, s.Marker} {
		if id != "" && (!s.Linked() || id != cur) {
			return id
		}
	}
	return ""
}

// Disagreements are the places that have another id than Current, as "folder tag 1".
func (s LinkSource) Disagreements() []string {
	cur := s.Current()
	if cur == "" {
		return nil
	}
	var out []string
	for _, b := range s.Bindings {
		if b.ID != cur {
			out = append(out, fmt.Sprintf("%s binding %s", b.Provider, b.ID))
		}
	}
	for _, id := range s.Library {
		if id != cur {
			out = append(out, "library "+id)
		}
	}
	if s.Marker != "" && s.Marker != cur {
		out = append(out, libmangal.FilenameMangaDirInfo+" "+s.Marker)
	}
	if s.Tag != "" && s.Tag != cur {
		out = append(out, "folder tag "+s.Tag)
	}
	return out
}

// Where says where Current comes from and what disagrees, as "binding, library;
// disagree: folder tag 1".
func (s LinkSource) Where() string {
	cur := s.Current()
	var from []string
	if slices.ContainsFunc(s.Bindings, func(b storage.Binding) bool { return b.ID == cur }) {
		from = append(from, "binding")
	}
	if slices.Contains(s.Library, cur) {
		from = append(from, "library")
	}
	if s.Marker == cur && cur != "" {
		from = append(from, libmangal.FilenameMangaDirInfo)
	}
	if s.Tag == cur && cur != "" {
		from = append(from, "folder tag")
	}
	where := strings.Join(from, ", ")
	if d := s.Disagreements(); len(d) != 0 {
		where += "; disagree: " + strings.Join(d, ", ")
	}
	return where
}

// LinkInfo is what tells a library manga's metadata links.
type LinkInfo struct {
	Manga   storage.Manga
	Sources []LinkSource
	// Marker is the folder's .libmangal.json, nil if it has none (or no folder).
	Marker *libmangal.MangaDirInfo
}

// Primary is the source whose metadata names the folder and the downloads: the one picked
// (storage.Binding.Primary, of its current source's bindings), else the first linked by
// priority.
func (i LinkInfo) Primary() metadata.IDCode {
	return primaryIn(i.Current(), i.picked())
}

// picked is the source picked as the primary one, "" for none.
func (i LinkInfo) picked() metadata.IDCode {
	for _, s := range i.Sources {
		if len(s.Bindings) != 0 && s.Bindings[0].Primary {
			return s.Code
		}
	}
	return ""
}

// primaryIn is picked when links has it, else the first source of links by priority
// (LinkSources: storage.SortBindings' order); "" for no links.
func primaryIn(links Links, picked metadata.IDCode) metadata.IDCode {
	if picked != "" && links[picked] != "" {
		return picked
	}
	for _, code := range LinkSources {
		if links[code] != "" {
			return code
		}
	}
	return ""
}

// Source is the LinkSource of the code.
func (i LinkInfo) Source(code metadata.IDCode) LinkSource {
	for _, s := range i.Sources {
		if s.Code == code {
			return s
		}
	}
	return LinkSource{Code: code}
}

// Current are the ids the manga has (LinkSource.Current), by source.
func (i LinkInfo) Current() Links {
	links := Links{}
	for _, s := range i.Sources {
		if id := s.Current(); id != "" {
			links[s.Code] = id
		}
	}
	return links
}

// LinkInfo reads what tells the manga's links: its ids, its sources' bindings, its
// .libmangal.json and its folder's name.
func (f Files) LinkInfo(manga storage.Manga) (LinkInfo, error) {
	bound, err := f.boundOf(manga)
	if err != nil {
		return LinkInfo{Manga: manga}, err
	}
	var marker *libmangal.MangaDirInfo
	if manga.Dir != "" {
		info, err := libmangal.ReadMangaDirInfo(f.FS, manga.Path())
		switch {
		case err == nil:
			marker = &info
		case !errors.Is(err, fs.ErrNotExist):
			// an invalid one is like none, as for scans
		}
	}
	return LinkInfoOf(manga, bound, marker), nil
}

// boundOf are the bindings of the manga's sources, the current source's first.
func (f Files) boundOf(manga storage.Manga) ([]storage.Binding, error) {
	bindings := storage.Bindings{DB: f.Library.DB}
	var bound []storage.Binding
	for _, src := range manga.Sources {
		list, err := bindings.Get(src.Provider, src.MangaID)
		if err != nil {
			return nil, err
		}
		bound = append(bound, list...)
	}
	return bound, nil
}

// LinkInfoOf is the manga's LinkInfo from its sources' bindings (the current source's
// first) and its .libmangal.json (nil for none); the folder tags come from its name.
func LinkInfoOf(manga storage.Manga, bound []storage.Binding, marker *libmangal.MangaDirInfo) LinkInfo {
	info := LinkInfo{Manga: manga, Marker: marker}
	var tags []metadata.ID
	if manga.Dir != "" {
		tags = tagIDs(manga.Dir)
	}
	for _, code := range LinkSources {
		s := LinkSource{Code: code}
		for _, id := range manga.MetadataIDs {
			if id.Code == code && !slices.Contains(s.Library, id.Raw) {
				s.Library = append(s.Library, id.Raw)
			}
		}
		for _, b := range bound {
			if b.Source == code {
				s.Bindings = append(s.Bindings, b)
			}
		}
		if marker != nil {
			s.Marker = idOf(marker.MetadataIDs, code)
		}
		s.Tag = idOf(tags, code)
		info.Sources = append(info.Sources, s)
	}
	return info
}

func idOf(ids []metadata.ID, code metadata.IDCode) string {
	for _, id := range ids {
		if id.Code == code {
			return id.Raw
		}
	}
	return ""
}

// tagIDs are the metadata sites' ids in a folder name's tags ("[alid-N]"), not the
// providers' ("[mangaplus-N]").
func tagIDs(name string) []metadata.ID {
	var ids []metadata.ID
	for _, id := range metadata.ParseTags(name) {
		if id.Source != metadata.IDSourceProvider {
			ids = append(ids, id)
		}
	}
	return ids
}

// Linker changes the metadata links of library mangas.
type Linker struct {
	Files
	Loaders []libmangal.ProviderLoader
	// MangaName is the manga name template, Metadata looks up the AniList metadata of ids
	// (nil if none): together they tell the folder name a link implies.
	MangaName func(libmangal.NameInput) string
	Metadata  func(ctx context.Context, ids []metadata.ID) (metadata.Metadata, error)
}

// LinkChange is a source's id changing.
type LinkChange struct {
	Code metadata.IDCode
	// Old are the ids it had (its own, bindings, .libmangal.json), New the one it gets ("" removes).
	Old []string
	New string
}

// LinkWatch is a watch of the manga, not one of its sources, bound to another id.
type LinkWatch struct {
	Watch     storage.Watch
	Code      metadata.IDCode
	Has, Want string
}

// LinkOther is another library manga with the id: they're the same manga, to merge.
type LinkOther struct {
	Manga storage.Manga
	Code  metadata.IDCode
	ID    string
}

// LinkPlan is what changing a library manga's links does: its own ids, its sources'
// bindings and its .libmangal.json get the new ids, the old ones go. Rename, Watches and
// Others are changes it implies, done only when asked (LinkOptions) or not at all.
type LinkPlan struct {
	Info LinkInfo
	// Links are the asked links, Changes what really changes.
	Links   Links
	Changes []LinkChange
	// Marker is the folder's new .libmangal.json, nil when it has none or it doesn't change.
	Marker *libmangal.MangaDirInfo
	// Bindings are the provider mangas whose bindings change (its sources), Watched the
	// watch of each (0 if none).
	Bindings [][2]string
	Watched  []int64
	Root     string

	// Primary is the source made the primary one (PlanOptions.Primary), empty when it
	// doesn't change; WasPrimary the one before.
	Primary, WasPrimary metadata.IDCode

	// Rename is the folder's rename to the name the template gives with the links (the
	// primary's metadata), nil if it keeps its name; RenameNote why it wasn't worked out.
	Rename     *Rename
	RenameNote string
	Watches    []LinkWatch
	Others     []LinkOther
}

// Manga is the plan's library manga.
func (p LinkPlan) Manga() storage.Manga { return p.Info.Manga }

// Implied is true when the plan implies changes to ask about.
func (p LinkPlan) Implied() bool {
	return p.Rename != nil && p.Rename.Skip == "" || len(p.Watches) != 0
}

// LinkOptions are the implied changes ApplyLinks also makes.
type LinkOptions struct {
	Rename, Watches bool
}

// PlanOptions say what PlanLinks works out.
type PlanOptions struct {
	// NoImplied skips the implied changes (the rename's metadata lookup, watches, others).
	NoImplied bool
	// Primary makes the source (linked, or in the links) the primary one.
	Primary metadata.IDCode
}

// PlanLinks plans giving the manga the links (the sources not in it keep theirs).
func (l Linker) PlanLinks(ctx context.Context, manga storage.Manga, links Links, opts PlanOptions) (LinkPlan, error) {
	info, err := l.LinkInfo(manga)
	if err != nil {
		return LinkPlan{}, fmt.Errorf("links of %q: %w", manga.Title, err)
	}
	plan := LinkPlan{Info: info, Links: links, Root: l.Root}
	for _, src := range manga.Sources {
		plan.Bindings = append(plan.Bindings, [2]string{src.Provider, src.MangaID})
	}
	for _, code := range LinkSources {
		id, ok := links[code]
		if !ok {
			continue
		}
		s := info.Source(code)
		var old []string
		add := func(o string) {
			if o != "" && !slices.Contains(old, o) {
				old = append(old, o)
			}
		}
		for _, o := range s.Library {
			add(o)
		}
		for _, b := range s.Bindings {
			add(b.ID)
		}
		add(s.Marker)
		// its own id, every source's binding and the marker's (when it has one) are it already
		var has bool
		if id == "" {
			has = len(old) == 0
		} else {
			has = slices.Equal(s.Library, []string{id}) && (info.Marker == nil || s.Marker == id) &&
				len(s.Bindings) == len(manga.Sources) && !slices.ContainsFunc(s.Bindings, func(b storage.Binding) bool { return b.ID != id })
		}
		if !has {
			plan.Changes = append(plan.Changes, LinkChange{Code: code, Old: old, New: id})
		}
	}
	if info.Marker != nil {
		ids := storage.ReplaceIDs(info.MarkerIDs(), links)
		if !sameIDSet(ids, info.Marker.MetadataIDs) {
			marker := *info.Marker
			marker.MetadataIDs = ids
			plan.Marker = &marker
		}
	}
	final := info.Current()
	for code, id := range links {
		if id == "" {
			delete(final, code)
		} else {
			final[code] = id
		}
	}
	if opts.Primary != "" {
		if final[opts.Primary] == "" {
			return plan, fmt.Errorf("links of %q: %s isn't linked, it can't be the primary", manga.Title, sourceName(opts.Primary))
		}
		// what it is with the new links
		if was := primaryIn(final, info.picked()); was != opts.Primary {
			plan.Primary, plan.WasPrimary = opts.Primary, was
		}
	}
	if opts.NoImplied {
		return plan, nil
	}
	if err := l.planRename(ctx, &plan, final); err != nil {
		return plan, fmt.Errorf("links of %q: %w", manga.Title, err)
	}
	if err := l.planWatches(&plan, final); err != nil {
		return plan, fmt.Errorf("links of %q: %w", manga.Title, err)
	}
	if err := l.planOthers(&plan, links); err != nil {
		return plan, fmt.Errorf("links of %q: %w", manga.Title, err)
	}
	return plan, nil
}

// sameIDSet is true when a and b have the same ids, in any order.
func sameIDSet(a, b []metadata.ID) bool {
	key := func(ids []metadata.ID) []string {
		var keys []string
		for _, id := range ids {
			keys = append(keys, string(id.Code)+":"+id.Raw)
		}
		slices.Sort(keys)
		return keys
	}
	return slices.Equal(key(a), key(b))
}

// MarkerIDs are the metadata ids the manga's .libmangal.json gets, every one the library
// knows: the id of each link source (LinkSource.Current, else the one the folder has, so a
// rewrite doesn't lose an id no scan adopted yet), then the ids of other sources (e.g.
// AnimePlanet) its own ids and its marker have.
func (i LinkInfo) MarkerIDs() []metadata.ID {
	var ids []metadata.ID
	for _, s := range i.Sources {
		if id, ok := (storage.Binding{Source: s.Code, ID: cmp.Or(s.Current(), s.Marker, s.Tag)}).MetadataID(); ok {
			ids = append(ids, id)
		}
	}
	others := slices.Clone(i.Manga.MetadataIDs)
	if i.Marker != nil {
		others = append(others, i.Marker.MetadataIDs...)
	}
	for _, id := range others {
		if id.Source == metadata.IDSourceProvider || id.Raw == "" || slices.Contains(LinkSources, id.Code) ||
			slices.ContainsFunc(ids, func(o metadata.ID) bool { return o.Code == id.Code }) {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// MarkerStale is true when the folder has a .libmangal.json whose metadata ids aren't
// MarkerIDs (what SyncMarker writes).
func (i LinkInfo) MarkerStale() bool {
	return i.Marker != nil && !sameIDSet(i.MarkerIDs(), i.Marker.MetadataIDs)
}

// SyncMarker gives the manga's .libmangal.json the metadata ids the library knows
// (LinkInfo.MarkerIDs, journaled), the new one and false when it has none (or a broken
// one) or has them already.
func (f Files) SyncMarker(m storage.Manga, dryRun bool) (libmangal.MangaDirInfo, bool, error) {
	info, err := f.LinkInfo(m)
	if err != nil || info.Marker == nil {
		return libmangal.MangaDirInfo{}, false, err
	}
	if !info.MarkerStale() {
		return *info.Marker, false, nil
	}
	marker := *info.Marker
	marker.MetadataIDs = info.MarkerIDs()
	if !dryRun {
		if err := writeDirInfo(f.FS, f.Journal, m.Path(), marker, f.Modes.File); err != nil {
			return marker, false, fmt.Errorf("write the %s of %q: %w", libmangal.FilenameMangaDirInfo, m.Title, err)
		}
	}
	return marker, true, nil
}

// planRename works out the folder name the template gives with the primary link's metadata.
func (l Linker) planRename(ctx context.Context, plan *LinkPlan, final Links) error {
	m := plan.Manga()
	picked := cmp.Or(plan.Primary, plan.Info.picked())
	primary := primaryIn(final, picked)
	switch {
	case m.Dir == "":
		return nil
	case l.MangaName == nil || l.Metadata == nil:
		return nil
	case primary == "":
		plan.RenameNote = "no metadata link, the folder name isn't checked"
		return nil
	}
	id, _ := storage.Binding{Source: primary, ID: final[primary]}.MetadataID()
	report(ctx, Progress{Message: "looking up metadata"})
	meta, err := l.Metadata(ctx, []metadata.ID{id})
	if err != nil {
		return fmt.Errorf("metadata: %w", err)
	}
	if metadata.Validate(meta) != nil {
		plan.RenameNote = fmt.Sprintf("no %s metadata for %s, the folder name isn't checked", sourceName(primary), id.Raw)
		return nil
	}
	provider, info := l.folderManga(plan.Info)
	name := l.MangaName(libmangal.NameInput{Provider: provider, Manga: info, Metadata: meta})
	if name == "" || name == m.Dir {
		return nil
	}
	r := Rename{From: m.Path(), To: filepath.Join(m.Parent, name)}
	if exists, err := afero.Exists(l.FS, r.To); err != nil {
		return err
	} else if exists && !sameFile(l.FS, r.From, r.To) {
		r.Skip = "a folder of that name exists"
	}
	plan.Rename = &r
	return nil
}

// folderManga is the provider and manga the folder's name comes from: its
// .libmangal.json's, else its current source's, else its provider directory and title.
func (l Linker) folderManga(info LinkInfo) (libmangal.ProviderInfo, mangadata.MangaInfo) {
	m := info.Manga
	provider := libmangal.ProviderInfo{ID: filepath.Base(m.Parent), Name: filepath.Base(m.Parent)}
	manga := mangadata.MangaInfo{Title: m.Title}
	switch {
	case info.Marker != nil && info.Marker.Provider != "":
		provider = libmangal.ProviderInfo{ID: info.Marker.Provider, Name: info.Marker.Provider}
		manga = info.Marker.Manga
	case len(m.Sources) != 0:
		provider = libmangal.ProviderInfo{ID: m.Sources[0].Provider, Name: m.Sources[0].Provider}
		manga = mangadata.MangaInfo{ID: m.Sources[0].MangaID, Title: cmp.Or(m.Sources[0].Title, m.Title)}
	}
	if loader, _, ok := libmangal.FindLoader(l.Loaders, provider.ID); ok {
		provider = loader.Info()
	}
	return provider, manga
}

// planWatches lists the manga's watches (not of its sources, those follow) bound to other
// ids than the links.
func (l Linker) planWatches(plan *LinkPlan, final Links) error {
	watches := storage.Watches{DB: l.Library.DB}
	list, err := watches.List()
	if err != nil {
		return err
	}
	bindings := storage.Bindings{DB: l.Library.DB}
	m := plan.Manga()
	plan.Watched = make([]int64, len(plan.Bindings))
	for _, w := range list {
		if i := slices.Index(plan.Bindings, [2]string{w.Provider, w.MangaID}); i >= 0 {
			// its binding follows, as the source's
			plan.Watched[i] = w.ID
			continue
		}
		if w.LibraryManga != m.ID {
			continue
		}
		bound, err := bindings.Get(w.Provider, w.MangaID)
		if err != nil {
			return err
		}
		for _, code := range LinkSources {
			if _, asked := plan.Links[code]; !asked {
				continue
			}
			want, has := final[code], ""
			for _, b := range bound {
				if b.Source == code {
					has = b.ID
				}
			}
			if has != want {
				plan.Watches = append(plan.Watches, LinkWatch{Watch: w, Code: code, Has: has, Want: want})
			}
		}
	}
	return nil
}

// planOthers lists the other library mangas with one of the new ids.
func (l Linker) planOthers(plan *LinkPlan, links Links) error {
	mangas, err := l.Library.Mangas()
	if err != nil {
		return err
	}
	bindings, err := storage.Bindings{DB: l.Library.DB}.List("", "")
	if err != nil {
		return err
	}
	bySource := map[[2]string][]storage.Binding{}
	for _, b := range bindings {
		bySource[[2]string{b.Provider, b.MangaID}] = append(bySource[[2]string{b.Provider, b.MangaID}], b)
	}
	for _, other := range mangas {
		if other.ID == plan.Manga().ID {
			continue
		}
		for _, code := range LinkSources {
			id := links[code]
			if id == "" {
				continue
			}
			has := slices.ContainsFunc(other.MetadataIDs, func(mid metadata.ID) bool { return mid.Code == code && mid.Raw == id })
			for _, src := range other.Sources {
				has = has || slices.ContainsFunc(bySource[[2]string{src.Provider, src.MangaID}], func(b storage.Binding) bool { return b.Source == code && b.ID == id })
			}
			if has {
				plan.Others = append(plan.Others, LinkOther{Manga: other, Code: code, ID: id})
				break
			}
		}
	}
	return nil
}

// sourceName is the name of a link source (SourceName).
func sourceName(code metadata.IDCode) string { return SourceName(code) }

// Lines describe the changes, one per line.
func (p LinkPlan) Lines() []string { return i18n.Strings(p.Texts()) }

// Texts are Lines as messages of the dictionary.
func (p LinkPlan) Texts() []i18n.Msg {
	m := p.Manga()
	out := []i18n.Msg{msg("plan.line.link.head", "title", m.Title, "manga", m.Ref().String())}
	if len(p.Changes) == 0 {
		out = append(out, msg("plan.line.link.has_them"))
	}
	for _, c := range p.Changes {
		var was []string
		for _, o := range c.Old {
			if o != c.New {
				was = append(was, o)
			}
		}
		old := strings.Join(was, ", ")
		switch {
		case c.New == "" && old == "":
			out = append(out, msg("plan.line.link.remove_none", "site", sourceName(c.Code)))
		case c.New == "":
			out = append(out, msg("plan.line.link.remove", "site", sourceName(c.Code), "old", old))
		case old == "":
			out = append(out, msg("plan.line.link.set", "site", sourceName(c.Code), "new", c.New))
		default:
			out = append(out, msg("plan.line.link.change", "site", sourceName(c.Code), "old", old, "new", c.New))
		}
	}
	if p.Primary != "" {
		if p.WasPrimary != "" {
			out = append(out, msg("plan.line.link.primary", "was", sourceName(p.WasPrimary), "site", sourceName(p.Primary)))
		} else {
			out = append(out, msg("plan.line.link.primary_default", "site", sourceName(p.Primary)))
		}
	}
	if len(p.Changes) != 0 {
		var where []string
		if len(p.Bindings) != 0 {
			var b []string
			for i, k := range p.Bindings {
				if i < len(p.Watched) && p.Watched[i] != 0 {
					b = append(b, i18n.T("plan.line.part.binding_watch", map[string]string{"provider": k[0], "id": k[1], "watch": strconv.FormatInt(p.Watched[i], 10)}))
				} else {
					b = append(b, k[0]+" "+k[1])
				}
			}
			where = append(where, i18n.T("plan.line.part.bindings_of", map[string]string{"bindings": strings.Join(b, ", ")}))
		}
		where = append(where, i18n.T("plan.line.part.library", nil))
		if p.Marker != nil {
			where = append(where, libmangal.FilenameMangaDirInfo)
		} else if p.Info.Marker == nil && m.Dir != "" {
			where = append(where, i18n.T("plan.line.part.no_marker", map[string]string{"file": libmangal.FilenameMangaDirInfo}))
		}
		out = append(out, msg("plan.line.link.in", "where", strings.Join(where, ", ")))
	}
	return out
}

// ImpliedHow is how a frontend makes each implied change (its flags, keys or commands),
// empty for none: Merge of the library mangas keep and other, Mark writes the missing marker.
type ImpliedHow struct {
	Rename, Watches, Mark string
	Merge                 func(keep, other int64) string
}

// ImpliedLines describe the implied changes and how to make them.
func (p LinkPlan) ImpliedLines(how ImpliedHow) []string {
	rel := func(path string) string {
		if r, err := filepath.Rel(p.Root, path); err == nil && p.Root != "" && isInside(p.Root, path) {
			return r
		}
		return path
	}
	var lines []string
	if r := p.Rename; r != nil {
		lines = append(lines, i18n.T("plan.implied.rename", nil),
			i18n.T("plan.implied.rename_from", map[string]string{"path": rel(r.From)}),
			i18n.T("plan.implied.rename_to", map[string]string{"path": rel(r.To)}))
		if r.Skip != "" {
			lines = append(lines, i18n.T("plan.implied.rename_skip", map[string]string{"reason": r.Skip}))
		} else if h := how.Rename; h != "" {
			lines = append(lines, i18n.T("plan.implied.rename_how", map[string]string{"how": h}))
		}
	}
	for _, w := range p.Watches {
		none := i18n.T("plan.implied.none", nil)
		has, want := cmp.Or(w.Has, none), cmp.Or(w.Want, none)
		args := map[string]string{"watch": strconv.FormatInt(w.Watch.ID, 10), "provider": w.Watch.Provider, "id": w.Watch.MangaID, "site": sourceName(w.Code), "has": has, "want": want, "how": how.Watches}
		if how.Watches != "" {
			lines = append(lines, i18n.T("plan.implied.watch_how", args))
		} else {
			lines = append(lines, i18n.T("plan.implied.watch", args))
		}
	}
	for _, o := range p.Others {
		keep, other := o.Manga, p.Manga()
		if compareKeep(DuplicateManga{Manga: other}, DuplicateManga{Manga: keep}) < 0 {
			keep, other = other, keep
		}
		args := map[string]string{"manga": o.Manga.Ref().String(), "title": strconv.Quote(o.Manga.Title), "site": sourceName(o.Code), "site_id": o.ID}
		if how.Merge != nil {
			args["how"] = how.Merge(keep.ID, other.ID)
			lines = append(lines, i18n.T("plan.implied.merge_how", args))
		} else {
			lines = append(lines, i18n.T("plan.implied.merge", args))
		}
	}
	if how.Mark != "" && len(p.Changes) != 0 && p.Marker == nil && p.Info.Marker == nil && p.Manga().Dir != "" {
		lines = append(lines, i18n.T("plan.implied.mark", map[string]string{"how": how.Mark, "file": libmangal.FilenameMangaDirInfo}))
	}
	return lines
}

// ApplyLinks does the plan (and the implied changes opts asks for): the .libmangal.json
// first, then the rename, then the library and the bindings in one transaction.
func (f Files) ApplyLinks(plan LinkPlan, opts LinkOptions) error {
	return f.ApplyLinksContext(context.Background(), plan, opts)
}

// ApplyLinksContext is ApplyLinks, a rename across drives reporting its progress to ctx
// and stopped when it's done.
func (f Files) ApplyLinksContext(ctx context.Context, plan LinkPlan, opts LinkOptions) error {
	m := plan.Manga()
	fail := func(err error) error { return fmt.Errorf("link %q: %w", m.Title, err) }
	// what was done goes back when a later step fails
	var undo []func() error
	rollback := func(err error) error {
		for _, u := range slices.Backward(undo) {
			if undoErr := u(); undoErr != nil {
				return fail(fmt.Errorf("%w (and undoing it: %w)", err, undoErr))
			}
		}
		return fail(err)
	}
	if plan.Marker != nil {
		marker := filepath.Join(m.Path(), libmangal.FilenameMangaDirInfo)
		old, err := readIfExists(f.FS, marker)
		if err != nil {
			return fail(err)
		}
		if err := writeDirInfo(f.FS, f.Journal, m.Path(), *plan.Marker, f.Modes.File); err != nil {
			return fail(fmt.Errorf("write %s: %w", libmangal.FilenameMangaDirInfo, err))
		}
		undo = append(undo, func() error {
			if old == nil {
				return f.FS.Remove(marker)
			}
			return afero.WriteFile(f.FS, marker, old, f.Modes.File)
		})
	}
	change := storage.LinkChange{Manga: m.ID, Links: map[metadata.IDCode]string{}, Bindings: slices.Clone(plan.Bindings), At: time.Now(), Primary: plan.Primary}
	maps.Copy(change.Links, plan.Links)
	if opts.Watches {
		for _, w := range plan.Watches {
			if k := [2]string{w.Watch.Provider, w.Watch.MangaID}; !slices.Contains(change.Bindings, k) {
				change.Bindings = append(change.Bindings, k)
			}
		}
	}
	if opts.Rename && plan.Rename != nil && plan.Rename.Skip == "" {
		if err := applyRename(ctx, f.FS, f.Journal, *plan.Rename, f.Modes); err != nil {
			return rollback(err)
		}
		change.From, change.To = plan.Rename.From, plan.Rename.To
		// the rollback reports its copy too, and isn't stopped half way by a cancel
		undo = append(undo, func() error { return moveDir(context.WithoutCancel(ctx), f.FS, nil, change.To, change.From, f.Modes) })
	}
	if err := f.Library.SetLinks(change); err != nil {
		return rollback(err)
	}
	return nil
}
