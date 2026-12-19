package health

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// fsData is what the fs checks read from the download directory.
type fsData struct {
	// missing are the library mangas whose folder is gone
	missing map[int64]bool
	// markers are the library mangas' .libmangal.json, markerErrs the broken ones
	markers    map[int64]*libmangal.MangaDirInfo
	markerErrs map[int64]error
	// folders are the folders under the download directory that may be mangas
	folders []library.Folder
	// otherRoot is another existing directory with the missing mangas' folders
	otherRoot string
	trash     []library.TrashBatch
	// orphans are the files of the library mangas' .versions/ no version points to
	orphans map[int64][]string
}

// renameData is what library rename would do, with the cached metadata (fetched with the
// network checks); noMetadata are the folders it couldn't tell.
type renameData struct {
	renames    []library.Rename
	noMetadata int
}

// loadFS reads the library mangas' folders and markers, the folders under the download
// directory and the trash.
func (c Checker) loadFS(ctx context.Context, s *snapshot) error {
	if c.FS == nil {
		return errors.New("no filesystem")
	}
	d := &fsData{missing: map[int64]bool{}, markers: map[int64]*libmangal.MangaDirInfo{}, markerErrs: map[int64]error{}}
	var missing []storage.Manga
	for i, m := range s.mangas {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i%20 == 0 {
			c.progress(ctx, fmt.Sprintf("reading the folders: %d/%d", i, len(s.mangas)))
		}
		// an added manga's folder is planned, made by its first download
		if m.Dir == "" || m.State == storage.StateAdded {
			continue
		}
		exists, err := afero.DirExists(c.FS, m.Path())
		if err != nil {
			return err
		}
		if !exists {
			d.missing[m.ID] = true
			missing = append(missing, m)
			continue
		}
		if err := c.loadOrphans(m, d); err != nil {
			return err
		}
		info, err := libmangal.ReadMangaDirInfo(c.FS, m.Path())
		switch {
		case err == nil:
			d.markers[m.ID] = &info
		case !errors.Is(err, fs.ErrNotExist):
			d.markerErrs[m.ID] = err
		}
	}
	var err error
	if c.Root != "" {
		if d.folders, err = library.Folders(c.FS, c.Root, c.ProviderDirs); err != nil {
			return err
		}
		d.otherRoot = library.OtherRoot(c.FS, missing, c.Root, c.ProviderDirs)
		if d.trash, err = library.Trash(c.FS, c.Root); err != nil {
			return err
		}
	}
	s.fs = d
	return nil
}

// loadRenames plans library rename with the cached metadata, fetched (batched) when
// network.
func (c Checker) loadRenames(ctx context.Context, s *snapshot, network bool) error {
	if c.FS == nil || c.Root == "" || c.MangaName == nil || c.ProviderName == nil || c.Metadata == nil {
		return errors.New("not available")
	}
	d := &renameData{}
	n := library.Namer{
		FS: c.FS, Loaders: c.Loaders, ProviderName: c.ProviderName, MangaName: c.MangaName, Library: c.Library,
		Metadata: func(ctx context.Context, ids [][]metadata.ID) ([]metadata.Metadata, error) {
			return c.Metadata(ctx, ids, network)
		},
		NeedMetadata: true,
		OnNoMetadata: func(string) { d.noMetadata++ },
	}
	var err error
	if d.renames, err = n.Plan(ctx, c.Root, c.ProviderDirs); err != nil {
		return err
	}
	s.renames = d
	return nil
}

// mangaByPath is the library manga of the folder, false if none.
func (s *snapshot) mangaByPath(path string) (storage.Manga, bool) {
	for _, m := range s.mangas {
		if m.Dir != "" && m.Path() == path {
			return m, true
		}
	}
	return storage.Manga{}, false
}

// L1: library mangas whose folder is gone, with the other download directory that has
// them when there's one.
func checkMissing(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		if !s.fs.missing[m.ID] {
			continue
		}
		f := Finding{Severity: Warning, Subject: mangaSubject(m), MessageCode: "health.message.folder_gone", MessageArgs: map[string]string{"path": s.rel(m.Path())},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionScan}, {Kind: ActionForget, Manga: m.ID}},
				NoteCode: "health.note.scan_finds_folders_that",
				Action:   &Action{Kind: ActionForget, Manga: m.ID},
			}}
		if s.fs.otherRoot != "" {
			f.detail("health.detail.other_root", map[string]string{"other": s.fs.otherRoot, "root": s.root})
		}
		out = append(out, f)
	}
	return out
}

// L2: library mangas' folders without a .libmangal.json, as one summary: what scan --mark
// would write into each (renames and downloads know a folder by it).
func checkUnmarked(s *snapshot) []Finding {
	var items []Finding
	counts := map[library.MarkEvidence]int{}
	var mark []int64
	none := 0
	files := library.Files{Root: s.root}
	for _, m := range s.mangas {
		if m.Dir == "" || s.fs.missing[m.ID] || s.fs.markers[m.ID] != nil || s.fs.markerErrs[m.ID] != nil {
			continue
		}
		info, evidence := files.PlanMark(m, s.mark)
		f := Finding{Check: "L2", Category: Library, Severity: Info, Subject: mangaSubject(m)}
		if evidence == "" {
			none++
			f.say("health.message.no_marker_nothing", nil)
			f.Fix = Fix{Steps: []Action{{Kind: ActionLink, Manga: m.ID}},
				NoteCode: "health.note.link_or_download_then_mark"}
		} else {
			counts[evidence]++
			mark = append(mark, m.ID)
			as := info.Provider
			if as == "" {
				as = i18n.T("health.message.no_provider", nil)
			}
			if info.Manga.ID != "" {
				as += " " + info.Manga.ID
			}
			f.say("health.message.no_marker_would_write", map[string]string{"as": as, "evidence": string(evidence), "evidence_code": evidence.Code()})
			f.Fix = Fix{Steps: []Action{{Kind: ActionMark, Manga: m.ID}}, Action: &Action{Kind: ActionMark, Manga: m.ID}}
		}
		items = append(items, f)
	}
	if len(items) == 0 {
		return nil
	}
	f := Finding{Severity: Warning, Subject: Subject{Kind: "library", Name: "library"},
		MessageCode: "health.message.no_marker", MessageArgs: map[string]string{"n": strconv.Itoa(len(items)), "mark": strconv.Itoa(len(mark)), "none": strconv.Itoa(none)},
		Items: items,
		Fix: Fix{
			Steps:    []Action{{Kind: ActionMark}, {Kind: ActionFindings, Checks: []string{"L2"}}},
			NoteCode: "health.note.writes_undone_from_journal",
		}}
	f.detail("health.detail.no_marker_skipped", nil)
	f.detail("health.detail.no_marker_would_write", map[string]string{"source": strconv.Itoa(counts[library.MarkedFromSource]), "dir": strconv.Itoa(counts[library.MarkedFromDir]), "ids": strconv.Itoa(counts[library.MarkedFromIDs])})
	if len(mark) == 0 {
		f.Severity = Info
		f.Fix.Steps = f.Fix.Steps[1:]
		f.Fix.NoteCode = "health.note.link_or_download_list"
	} else {
		f.Fix.Action = &Action{Kind: ActionMark, Mangas: mark}
	}
	return []Finding{f}
}

// L9: folders under the download directory that aren't in the library (scan adds them).
func checkUntracked(s *snapshot) []Finding {
	var items []Finding
	for _, folder := range s.fs.folders {
		if _, ok := s.mangaByPath(folder.Path); ok {
			continue
		}
		if folder.Marker == nil && folder.MarkerErr == nil && !hasChapters(s, folder.Path) {
			continue
		}
		items = append(items, Finding{Check: "L9", Category: Library, Severity: Info, Subject: Subject{Kind: "folder", Name: s.rel(folder.Path)},
			MessageCode: "health.message.not_in_library", Fix: Fix{Steps: []Action{{Kind: ActionScan}}, Action: &Action{Kind: ActionScan}}})
	}
	if len(items) == 0 {
		return nil
	}
	f := Finding{Severity: Warning, Subject: Subject{Kind: "library", Name: "library"},
		MessageCode: "health.message.folders_not_in_library", MessageArgs: map[string]string{"n": strconv.Itoa(len(items))}, Items: items,
		Fix: Fix{Steps: []Action{{Kind: ActionScan}}, NoteCode: "health.note.adds_finds_moved_folders", Action: &Action{Kind: ActionScan}}}
	if len(items) == 1 {
		f.say("health.message.folder_not_in_library", map[string]string{"folder": items[0].Subject.Name})
	}
	for i, item := range items {
		if i == 10 {
			f.detail("health.detail.more", map[string]string{"n": strconv.Itoa(len(items) - 10)})
			break
		}
		f.detailPlain(item.Subject.Name)
	}
	return []Finding{f}
}

// hasChapters is true when the folder has a chapter file or folder (a cheap look, as
// scan would adopt it).
func hasChapters(s *snapshot, dir string) bool {
	entries, err := afero.ReadDir(s.fsys, dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			return true
		}
		if _, ok := libmangal.FormatOf(name); ok {
			return true
		}
	}
	return false
}

// L4: provider directories library rename would rename: a provider's old name (downloads
// reuse it), or a name that isn't the template's.
func checkProviderDirs(s *snapshot) []Finding {
	byDir := map[string][]library.Rename{}
	var dirs []string
	for _, r := range s.renames.renames {
		if r.ProviderDir == "" {
			continue
		}
		if _, ok := byDir[r.ProviderDir]; !ok {
			dirs = append(dirs, r.ProviderDir)
		}
		byDir[r.ProviderDir] = append(byDir[r.ProviderDir], r)
	}
	var out []Finding
	for _, dir := range dirs {
		renames := byDir[dir]
		name := filepath.Base(dir)
		f := Finding{Severity: Warning, Subject: Subject{Kind: "directory", Name: name},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionRename, Paths: []string{dir}}},
				NoteCode: "health.note.rename_one_undone",
				Action:   &Action{Kind: ActionRename, Paths: []string{dir}},
			}}
		to := ""
		for _, r := range renames {
			if r.From == dir && r.To != "" {
				to = filepath.Base(r.To)
			}
		}
		args := map[string]string{"name": name, "to": to, "n": strconv.Itoa(len(renames) - 1)}
		p, old := s.oldDirOf(name)
		args["provider"] = p
		switch {
		case old && to != "":
			f.say("health.message.provider_dir_old_rename", args)
		case old:
			f.say("health.message.provider_dir_old_merge", args)
		case to != "":
			f.say("health.message.provider_dir_template_rename", args)
		default:
			f.say("health.message.provider_dir_template_merge", args)
		}
		for i, r := range renames {
			if i == 8 {
				f.detail("health.detail.more", map[string]string{"n": strconv.Itoa(len(renames) - 8)})
				break
			}
			f.detailMsg(renameLine(s, r))
		}
		out = append(out, f)
	}
	return out
}

// oldDirOf is the provider (name) whose old name the directory has.
func (s *snapshot) oldDirOf(name string) (string, bool) {
	if s.providerName == nil {
		return "", false
	}
	for _, l := range s.loaders {
		info := l.Info()
		for _, old := range library.OldInfos(info) {
			if s.providerName(old) == name && s.providerName(info) != name {
				return info.Name, true
			}
		}
	}
	return "", false
}

func renameLine(s *snapshot, r library.Rename) i18n.Msg {
	switch {
	case r.Skip != "":
		return i18n.Msg{Code: "health.detail.rename_skip", Args: map[string]string{"from": s.rel(r.From), "reason": r.Skip}}
	case r.RemoveEmpty:
		return i18n.Msg{Code: "health.detail.rename_remove_empty", Args: map[string]string{"from": s.rel(r.From)}}
	}
	return i18n.Msg{Code: "health.detail.rename", Args: map[string]string{"from": s.rel(r.From), "to": s.rel(r.To)}}
}

// L5: manga folders whose name isn't the one the template gives (from the cached
// metadata, fetched with the network checks), as one summary.
func checkFolderNames(s *snapshot) []Finding {
	var items []Finding
	var paths []string
	for _, r := range s.renames.renames {
		if r.ProviderDir != "" || r.Chapter {
			continue
		}
		subject := Subject{Kind: "folder", Name: s.rel(r.From)}
		if m, ok := s.mangaByPath(r.From); ok {
			subject = mangaSubject(m)
		}
		f := Finding{Check: "L5", Category: Library, Severity: Info, Subject: subject,
			MessageCode: "health.message.rename_folder", MessageArgs: map[string]string{"from": s.rel(r.From), "to": filepath.Base(r.To)}}
		if r.Skip != "" {
			f.MessageCode, f.MessageArgs["skip"] = "health.message.rename_folder_skip", r.Skip
		} else {
			paths = append(paths, r.From)
			f.Fix = Fix{Steps: []Action{{Kind: ActionRename, Paths: []string{r.From}}}, NoteCode: "health.note.renames_pick_renames",
				Action: &Action{Kind: ActionRename, Paths: []string{r.From}}}
		}
		items = append(items, f)
	}
	var notChecked string
	if n := s.renames.noMetadata; n != 0 {
		notChecked = "health.message.rename_unchecked"
		if s.network {
			notChecked = "health.message.rename_unchecked_network"
		}
	}
	if len(items) == 0 {
		if notChecked == "" {
			return nil
		}
		f := Finding{Severity: Info, Subject: Subject{Kind: "library", Name: "library"}, Part: "unchecked", MessageCode: notChecked, MessageArgs: map[string]string{"n": strconv.Itoa(s.renames.noMetadata)}}
		if !s.network {
			f.Fix.Steps = []Action{{Kind: ActionFindings, Checks: []string{"L5"}, Network: true}}
		} else {
			f.Fix = Fix{Steps: []Action{{Kind: ActionFindings, Checks: []string{"M1"}}}, NoteCode: "health.note.ones_without_an_anilist"}
		}
		return []Finding{f}
	}
	f := Finding{Severity: Warning, Subject: Subject{Kind: "library", Name: "library"},
		MessageCode: "health.message.folders_not_named", MessageArgs: map[string]string{"n": strconv.Itoa(len(items))}, Items: items,
		Fix: Fix{
			Steps:    []Action{{Kind: ActionRename}, {Kind: ActionFindings, Checks: []string{"L5"}}},
			NoteCode: "health.note.rename_all_undone",
		}}
	if len(items) == 1 {
		f.say("health.message.folder_not_named", map[string]string{"rename": items[0].MessageText()})
	}
	if notChecked != "" {
		f.detail(notChecked, map[string]string{"n": strconv.Itoa(s.renames.noMetadata)})
	}
	if len(paths) != 0 {
		f.Fix.Action = &Action{Kind: ActionRename, Paths: paths}
	}
	return []Finding{f}
}

// L6: what's in the trash.
func checkTrash(s *snapshot) []Finding {
	files, size := 0, int64(0)
	for _, b := range s.fs.trash {
		files += b.Files
		size += b.Size
	}
	if files == 0 {
		return nil
	}
	return []Finding{{Severity: Info, Subject: Subject{Kind: "library", Name: "trash"},
		// a second count goes in as its own message
		MessageCode: "health.message.trash", MessageArgs: map[string]string{"n": strconv.Itoa(files), "size": stringutil.HumanSize(size), "batches": i18n.N("health.message.part.batches", len(s.fs.trash), nil)},
		Fix: Fix{
			Steps:    []Action{{Kind: ActionTrash}, {Kind: ActionEmptyTrash}},
			NoteCode: "health.note.see_batches_emptying_deletes",
			Action:   &Action{Kind: ActionEmptyTrash},
		}}}
}

// M4: broken .libmangal.json files (unreadable, invalid JSON): scans and renames take the
// folder for unmarked.
func checkBrokenMarkers(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		err := s.fs.markerErrs[m.ID]
		if err == nil {
			continue
		}
		out = append(out, Finding{Severity: Warning, Subject: mangaSubject(m),
			MessageCode: "health.message.broken_marker", MessageArgs: map[string]string{"error": markerError(err)},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionMark, Manga: m.ID}},
				NoteCode: "health.note.writes_libmangal_json_place",
				Action:   &Action{Kind: ActionMark, Manga: m.ID},
			}})
	}
	for _, folder := range s.fs.folders {
		if folder.MarkerErr == nil {
			continue
		}
		if _, ok := s.mangaByPath(folder.Path); ok {
			continue
		}
		path := filepath.Join(folder.Path, libmangal.FilenameMangaDirInfo)
		out = append(out, Finding{Severity: Warning, Subject: Subject{Kind: "folder", Name: s.rel(folder.Path)},
			MessageCode: "health.message.broken_marker", MessageArgs: map[string]string{"error": markerError(folder.MarkerErr)},
			Fix: Fix{
				Steps:    []Action{{Kind: ActionDelete, Paths: []string{path}}, {Kind: ActionScan}, {Kind: ActionMark}},
				NoteCode: "health.note.not_library_delete_scan",
			}})
	}
	return out
}

// markerError is the error without the path (the subject says it).
func markerError(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, libmangal.FilenameMangaDirInfo+": "); i >= 0 {
		return msg[i+len(libmangal.FilenameMangaDirInfo)+2:]
	}
	return msg
}

// markerFindings are M3's: .libmangal.json files whose provider manga isn't one of the
// library manga's sources, or whose metadata ids aren't the library's (no link disagrees).
func markerFindings(s *snapshot) []Finding {
	if s.fs == nil {
		return nil
	}
	var out []Finding
	for _, m := range s.mangas {
		marker := s.fs.markers[m.ID]
		if marker == nil {
			continue
		}
		what, missingID := library.MarkerDisagreementMsg(m, *marker, s.loaders)
		if what.Code == "" {
			if f, ok := staleMarker(s, m, marker); ok {
				out = append(out, f)
			}
			continue
		}
		f := Finding{Severity: Warning, Subject: mangaSubject(m), Part: "marker", MessageCode: "health.message.marker_disagrees", MessageArgs: nestedArg("what", what),
			Fix: Fix{
				Steps:    []Action{{Kind: ActionMark, Manga: m.ID}},
				NoteCode: "health.note.writes_libmangal_json_from",
				Action:   &Action{Kind: ActionMark, Manga: m.ID},
			}}
		if missingID {
			f.Severity = Info
			f.Fix.NoteCode = "health.note.marker_next_download"
		}
		out = append(out, f)
	}
	return out
}

// staleMarker is the finding of a .libmangal.json whose metadata ids aren't the
// library's, false when they are or a link disagrees (that finding's link rewrites it).
func staleMarker(s *snapshot, m storage.Manga, marker *libmangal.MangaDirInfo) (Finding, bool) {
	info := library.LinkInfoOf(m, s.sourceBindings(m), marker)
	if !info.MarkerStale() || slices.ContainsFunc(info.Sources, func(src library.LinkSource) bool { return len(src.Disagreements()) != 0 }) {
		return Finding{}, false
	}
	return Finding{Severity: Info, Subject: mangaSubject(m), Part: "marker-ids", MessageCode: "health.message.marker_ids",
		Fix: Fix{
			Steps:    []Action{{Kind: ActionMark, Manga: m.ID}},
			NoteCode: "health.note.writes_library_metadata",
			Action:   &Action{Kind: ActionMark, Manga: m.ID},
		}}, true
}

// L8: library mangas without a chapter (no download recorded) whose folder is there, but
// the added ones (their first download is to come).
func checkEmpty(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		if m.Chapters != 0 || m.State == storage.StateAdded || s.fs != nil && s.fs.missing[m.ID] {
			continue
		}
		code, args := "health.message.no_chapters_no_folder", map[string]string(nil)
		if m.Dir != "" {
			code, args = "health.message.no_chapters", map[string]string{"path": s.rel(m.Path())}
		}
		out = append(out, Finding{Severity: Info, Subject: mangaSubject(m), MessageCode: code, MessageArgs: args,
			Fix: Fix{
				Steps:    []Action{{Kind: ActionScan}, {Kind: ActionForget, Manga: m.ID}},
				NoteCode: "health.note.scan_adds_chapter_files",
				Action:   &Action{Kind: ActionForget, Manga: m.ID},
			}})
	}
	return out
}
