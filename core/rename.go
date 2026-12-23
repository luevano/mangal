package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/template"
)

// RenameReq renames manga (and provider) folders to the current name templates
// ("library rename"): Refresh gets the AniList metadata again, Chapters renames the
// chapter files too, Fallback the folders whose metadata isn't found. Paths keep only the
// renames of these folders and provider directories (a health finding's), Only (when
// not nil) only the renames from these paths (the selected ones). Cached only uses the
// cached metadata: folders without it aren't renamed.
type RenameReq struct {
	Refresh  bool     `json:"refresh,omitempty"`
	Chapters bool     `json:"chapters,omitempty"`
	Fallback bool     `json:"fallback,omitempty"`
	Cached   bool     `json:"cached,omitempty"`
	Paths    []string `json:"paths,omitempty"`
	Only     []string `json:"only,omitempty"`
}

func (RenameReq) Kind() Kind { return KindRename }

// forApply is the request planned again to apply it: from the metadata the plan cached.
func (r RenameReq) forApply() Change {
	r.Refresh = false
	return r
}

// planRenames is library rename's plan of the download directory (RenamePlan),
// only the renames of Paths when set; with, when set, changes the namer (a preview's).
func (r RenameReq) planRenames(ctx context.Context, c *Core, with ...func(*library.Namer)) (RenamePlan, error) {
	files, err := c.existingFiles()
	if err != nil {
		return RenamePlan{}, err
	}
	dir := files.Root
	plan := RenamePlan{Root: dir, disagree: map[string][]string{}}
	loaders, err := c.env.Loaders()
	if err != nil {
		return plan, err
	}
	namer := library.Namer{
		FS:           c.env.FS,
		Loaders:      loaders,
		ProviderName: c.env.ProviderName,
		MangaName:    c.env.MangaName,
		ChapterName:  c.env.ChapterName,
		Metadata:     c.env.MetadataBatch,
		Library:      files.Library,
		Fallback:     r.Fallback,
		OnDisagree: func(folder string, d []string) {
			for _, line := range d {
				plan.Disagree = append(plan.Disagree, fmt.Sprintf("%s: %s", plan.Rel(folder), line))
			}
			plan.disagree[folder] = d
		},
		OnFolder: func(f library.NamedFolder) { plan.named = append(plan.named, f) },
	}
	switch {
	case r.Cached:
		namer.Metadata, namer.NeedMetadata = c.env.MetadataCached, true
	case r.Refresh:
		namer.Metadata = c.env.MetadataFresh
	}
	for _, f := range with {
		f(&namer)
	}
	providerDirs := c.env.ProviderDirs()
	renames, err := namer.Plan(ctx, dir, providerDirs)
	if err != nil {
		return plan, err
	}
	if r.Chapters {
		mangas, err := files.Library.Mangas()
		if err != nil {
			return plan, err
		}
		chapters, err := namer.PlanChapters(ctx, mangas)
		if err != nil {
			return plan, err
		}
		var kept []library.Rename
		for _, r := range chapters {
			if r.Skip == "no chapter title recorded" {
				plan.Untitled++
				continue
			}
			kept = append(kept, r)
		}
		// before the folders: they use the paths of now
		renames = append(kept, renames...)
	}
	if r.Paths != nil {
		renames = slices.DeleteFunc(renames, func(rn library.Rename) bool {
			return !slices.Contains(r.Paths, rn.From) && !slices.Contains(r.Paths, rn.ProviderDir) &&
				// a picked folder's chapter files
				(!rn.Chapter || !slices.ContainsFunc(r.Paths, func(p string) bool { return strings.HasPrefix(rn.From, p+string(filepath.Separator)) }))
		})
	}
	plan.Renames = renames
	if unmarked, err := library.Unmarked(c.env.FS, dir, providerDirs); err == nil {
		plan.Unmarked = len(unmarked)
	}
	return plan, nil
}

func (r RenameReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	every := r
	every.Only = nil
	all, err := every.planRenames(ctx, c)
	if err != nil {
		return nil, err
	}
	return r.prepare(c, all), nil
}

// prepare is the plan of r's renames of all (every rename of r's options), its variants
// are other selections (Only).
func (r RenameReq) prepare(c *Core, all RenamePlan) *prepared {
	rp := all
	if r.Only != nil {
		rp.Renames = slices.DeleteFunc(slices.Clone(all.Renames), func(rn library.Rename) bool { return !slices.Contains(r.Only, rn.From) })
	}
	var lines planTexts
	var renames []library.Rename
	for _, rn := range rp.Renames {
		switch {
		case rn.NoMetadata && rn.Skip != "":
			// a warning
			continue
		}
		lines.msgs(rp.Text(rn))
		renames = append(renames, rn)
	}
	var warnings planTexts
	if noMetadata := rp.NoMetadata(); len(noMetadata) != 0 {
		warnings.add("plan.warning.no_metadata", map[string]string{"n": strconv.Itoa(len(noMetadata))})
	}
	if _, files := RenameCounts(rp.Renames); files != 0 {
		warnings.msgs(tx("plan.warning.layout.readers", "komga", "Komga", "kavita", "Kavita"))
	}
	rp.Folders, rp.Gone = rp.folders("", ""), nil
	rp.Folders = slices.DeleteFunc(rp.Folders, func(f RenameFolder) bool { return !f.Renamed && !f.Moved && len(f.Chapters) == 0 && f.Skip == "" })
	for _, rn := range renames {
		if rn.RemoveEmpty {
			rp.Gone = append(rp.Gone, rp.Rel(rn.From))
		}
	}
	folders, chapterFiles := RenameCounts(renames)
	sum := renameSummary(folders, chapterFiles)
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Warnings: warnings.en, WarningCodes: warnings.codes, Nothing: folders == 0 && chapterFiles == 0, Detail: rp},
		tables: libraryTables,
		vary: func(ch Change) (*prepared, bool) {
			v, ok := ch.(RenameReq)
			if !ok || v.Refresh != r.Refresh || v.Chapters != r.Chapters || v.Fallback != r.Fallback || v.Cached != r.Cached || !slices.Equal(v.Paths, r.Paths) {
				return nil, false
			}
			return v.prepare(c, all), true
		},
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			var done RenameResult
			defer func() { res.Detail = done }()
			files := c.files()
			return c.journaled(ctx, "rename", summary, res, func(j library.Journal) error {
				// the journal says what was renamed, not what was planned
				if op, ok := j.(interface {
					SetSummaryCode(summary, code string, args map[string]string)
				}); ok {
					defer func() {
						t := renameSummary(done.Folders, done.Files)
						op.SetSummaryCode(t.String(), t.Code, t.Args)
					}()
				}
				return library.ApplyRenamesContext(ctx, files.FS, files.Modes, files.Library, j, renames, func(i int, err error) {
					rn := renames[i]
					switch {
					case errors.Is(err, library.ErrNotEmpty):
						done.Kept++
						opts.lineMsg(res, tx("plan.line.kept_not_empty", "path", rp.Rel(rn.From)), false)
					case err != nil:
						done.Failed++
						opts.lineMsg(res, tx("plan.line.skipped_path", "path", rp.Rel(rn.From), "error", err.Error()), true)
					case rn.RemoveEmpty:
						opts.lineMsg(res, tx("plan.line.rename.removed", "path", rp.Rel(rn.From)), false)
					case rn.Chapter:
						done.Files++
						opts.lineMsg(res, rp.Text(rn), false)
					default:
						done.Folders++
						opts.lineMsg(res, rp.Text(rn), false)
					}
				})
			})
		},
	}
}

// RenamePreview is what the manga name templates would do to the library's folders, for the
// template editors: the templates' problems (no folders then) or every folder.
type RenamePreview struct {
	MangaError    *TemplateProblem `json:"manga_error,omitempty"`
	FallbackError *TemplateProblem `json:"fallback_error,omitempty"`
	Folders       []RenameFolder   `json:"folders"`
}

// TemplateProblem is a manga name template's error on the API (template.Problem).
type TemplateProblem struct {
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	Col     int    `json:"col,omitempty"`
}

// TemplateRef is a field or function of the manga name templates on the API (template.Ref).
type TemplateRef struct {
	Expr        string `json:"expr"`
	Description string `json:"description"`
	Example     string `json:"example"`
	Metadata    bool   `json:"metadata,omitempty"`
	Func        bool   `json:"func,omitempty"`
}

// RenameReference is every field and function a manga name template (and its fallback) has.
func RenameReference() []TemplateRef {
	refs := template.MangaReference()
	out := make([]TemplateRef, len(refs))
	for i, r := range refs {
		out[i] = TemplateRef(r)
	}
	return out
}

func checkManga(tmpl string, fallback bool) *TemplateProblem {
	p := template.CheckManga(tmpl, fallback)
	if p == nil {
		return nil
	}
	tp := TemplateProblem(*p)
	return &tp
}

// RenameFolder is a manga folder in a RenamePreview, its paths relative to the download
// directory: To is From when it stays. Renamed is a new folder name, Moved another provider
// folder; Skip is why it isn't (To is what it would be). Manga is its library manga (0 if
// none), MetadataCode and MetadataID the metadata that names it, none with Fallback (the
// fallback template named it). Gaps are what keeps it from its name (or from the right one).
type RenameFolder struct {
	From         string          `json:"from"`
	To           string          `json:"to"`
	Renamed      bool            `json:"renamed,omitempty"`
	Moved        bool            `json:"moved,omitempty"`
	Skip         string          `json:"skip,omitempty"`
	Manga        int64           `json:"manga,omitempty"`
	MetadataCode string          `json:"metadata_code,omitempty"`
	MetadataID   string          `json:"metadata_id,omitempty"`
	Fallback     bool            `json:"fallback,omitempty"`
	Chapters     []RenameChapter `json:"chapters,omitempty"`
	Gaps         []RenameGap     `json:"gaps,omitempty"`
}

// RenameChapter is a chapter file's rename in a RenameFolder, its paths relative to the
// folder; Skip is why it isn't.
type RenameChapter struct {
	From string `json:"from"`
	To   string `json:"to"`
	Skip string `json:"skip,omitempty"`
}

// RenameGap is something a folder lacks, Kind what (the fix): template (the template
// failed on it, the default name is used), no_metadata (nothing linked: link one),
// lookup_failed (its metadata wasn't found: it keeps its name), unadopted (a folder tag's
// id nothing links: scan), not_in_library (scan), no_marker (no .libmangal.json: write
// markers), disagree (its ids disagree with its links, the links are used).
type RenameGap struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// PreviewRename is what library rename (with the chapters) would do with these manga
// name templates (empty: the saved ones), checked first.
func (c *Core) PreviewRename(ctx context.Context, mangaTemplate, fallbackTemplate string) (RenamePreview, error) {
	p := RenamePreview{Folders: []RenameFolder{}}
	if mangaTemplate != "" {
		p.MangaError = checkManga(mangaTemplate, false)
	}
	if fallbackTemplate != "" {
		p.FallbackError = checkManga(fallbackTemplate, true)
	}
	if p.MangaError != nil || p.FallbackError != nil {
		return p, nil
	}
	plan, err := RenameReq{Chapters: true}.planRenames(ctx, c, func(n *library.Namer) {
		n.MangaName = template.MangaWith(mangaTemplate, fallbackTemplate)
	})
	if err != nil {
		return p, err
	}
	p.Folders = plan.folders(mangaTemplate, fallbackTemplate)
	dirMoves := plan.dirMoves()
	unmarked, err := library.Unmarked(c.env.FS, plan.Root, c.env.ProviderDirs())
	if err != nil {
		return p, err
	}
	for _, path := range unmarked {
		rel := plan.Rel(path)
		row := RenameFolder{From: rel, To: rel, Fallback: true,
			Gaps: []RenameGap{{Kind: "no_marker", Message: "no .libmangal.json: rename can't tell its manga (write markers)"}}}
		// it still moves with its provider folder
		if rn, ok := dirMoves[filepath.Dir(path)]; ok {
			row.To, row.Moved = plan.Rel(filepath.Join(rn.To, filepath.Base(path))), true
		}
		p.Folders = append(p.Folders, row)
	}
	slices.SortFunc(p.Folders, func(a, b RenameFolder) int { return strings.Compare(a.From, b.From) })
	return p, nil
}

// idList are metadata ids as "AniList 30002, Kitsu 8".
func idList(ids []metadata.ID) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = client.SourceName(id.Code) + " " + id.Raw
	}
	return strings.Join(parts, ", ")
}

// folders are the manga folders the plan names, as a RenamePreview has them (with these
// manga name templates, empty: the saved ones).
func (plan RenamePlan) folders(mangaTemplate, fallbackTemplate string) []RenameFolder {
	folders := []RenameFolder{}
	folderRenames := map[string]library.Rename{}
	dirMoves := map[string]library.Rename{}
	mangaMoves := map[string]library.Rename{}
	for _, rn := range plan.Renames {
		switch {
		case rn.Chapter || rn.RemoveEmpty:
		case rn.ProviderDir == "":
			folderRenames[rn.From] = rn
		case rn.From == rn.ProviderDir:
			dirMoves[rn.From] = rn
		default:
			mangaMoves[rn.From] = rn
		}
	}
	for _, f := range plan.named {
		row := RenameFolder{From: plan.Rel(f.Path), Manga: f.LibraryID}
		// to is where it would go, at where it goes before the provider folder's move
		to, at := f.Path, f.Path
		if rn, ok := folderRenames[f.Path]; ok && !rn.NoMetadata {
			to, row.Skip = rn.To, rn.Skip
			if rn.Skip == "" {
				at = rn.To
			}
		}
		if rn, ok := mangaMoves[at]; ok {
			if rn.To != "" {
				to = filepath.Join(filepath.Dir(rn.To), filepath.Base(to))
			}
			row.Skip = cmp.Or(row.Skip, rn.Skip)
		} else if rn, ok := dirMoves[filepath.Dir(f.Path)]; ok {
			to = filepath.Join(rn.To, filepath.Base(to))
		}
		row.To = plan.Rel(to)
		row.Renamed = filepath.Base(to) != filepath.Base(f.Path)
		row.Moved = filepath.Dir(to) != filepath.Dir(f.Path)
		for _, rn := range plan.Renames {
			if rn.Chapter && strings.HasPrefix(rn.From, f.Path+string(filepath.Separator)) {
				from, _ := filepath.Rel(f.Path, rn.From)
				to, _ := filepath.Rel(f.Path, rn.To)
				row.Chapters = append(row.Chapters, RenameChapter{From: from, To: to, Skip: rn.Skip})
			}
		}
		_, fallback, err := template.MangaChecked(mangaTemplate, fallbackTemplate, f.Input)
		row.Fallback = fallback
		if !fallback {
			id := f.Input.Metadata.ID()
			row.MetadataCode, row.MetadataID = string(id.Code), id.Raw
		}
		gap := func(kind, format string, args ...any) {
			row.Gaps = append(row.Gaps, RenameGap{Kind: kind, Message: fmt.Sprintf(format, args...)})
		}
		if err != nil {
			gap("template", "the template failed on it: %s; the default name is used", err)
		}
		switch {
		case fallback && len(f.IDs) == 0:
			gap("no_metadata", "no metadata linked: the fallback template names it")
		case fallback:
			gap("lookup_failed", "no metadata found for %s: it keeps its name", idList(f.IDs))
		}
		for _, id := range f.Unadopted {
			gap("unadopted", "the folder name's %s id %s isn't linked: a scan adopts it", client.SourceName(id.Code), id.Raw)
		}
		if f.LibraryID == 0 {
			gap("not_in_library", "not in the library: a scan adds it")
		}
		for _, d := range plan.disagree[f.Path] {
			gap("disagree", "%s", d)
		}
		folders = append(folders, row)
	}
	return folders
}

// dirMoves are the plan's provider folder renames, by the folder.
func (plan RenamePlan) dirMoves() map[string]library.Rename {
	moves := map[string]library.Rename{}
	for _, rn := range plan.Renames {
		if !rn.Chapter && !rn.RemoveEmpty && rn.ProviderDir != "" && rn.From == rn.ProviderDir {
			moves[rn.From] = rn
		}
	}
	return moves
}
