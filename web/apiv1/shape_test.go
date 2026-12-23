package apiv1_test

import (
	"encoding"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

var update = flag.Bool("update", false, "rewrite testdata/shapes.golden")

// xGoTypes are the Go types web/openapi.yaml binds with x-go-type: their JSON is the API's
// without a spec diff.
var xGoTypes = map[string]reflect.Type{
	"i18n.Msg":                   reflect.TypeFor[i18n.Msg](),
	"libmangal.MangaCover":       reflect.TypeFor[libmangal.MangaCover](),
	"libmangal.ChapterLanguages": reflect.TypeFor[libmangal.ChapterLanguages](),
	"core.CheckRun":              reflect.TypeFor[core.CheckRun](),
	"core.ProviderStatus":        reflect.TypeFor[core.ProviderStatus](),
	"core.Watch":                 reflect.TypeFor[core.Watch](),
	"core.AddWatchRequest":       reflect.TypeFor[core.AddWatchRequest](),
	"core.PatchWatchRequest":     reflect.TypeFor[core.PatchWatchRequest](),
	"core.RelinkRequest":         reflect.TypeFor[core.RelinkRequest](),
	"core.HoldRequest":           reflect.TypeFor[core.HoldRequest](),
	"core.HoldResult":            reflect.TypeFor[core.HoldResult](),
	"core.CheckRequest":          reflect.TypeFor[core.CheckRequest](),
	"core.CheckResponse":         reflect.TypeFor[core.CheckResponse](),
	"core.CheckReport":           reflect.TypeFor[core.CheckReport](),
	"core.RemovedRun":            reflect.TypeFor[core.RemovedRun](),
	"core.Binding":               reflect.TypeFor[core.Binding](),
	"core.HealthFinding":         reflect.TypeFor[core.HealthFinding](),
	"core.HealthReport":          reflect.TypeFor[core.HealthReport](),
	"core.IDLookupPlan":          reflect.TypeFor[core.IDLookupPlan](),
	"core.CoverDetail":           reflect.TypeFor[core.CoverDetail](),
	"core.CoverDeleteDetail":     reflect.TypeFor[core.CoverDeleteDetail](),
	"core.DeletedCover":          reflect.TypeFor[core.DeletedCover](),
	"core.VersionDetail":         reflect.TypeFor[core.VersionDetail](),
	"core.RepackDetail":          reflect.TypeFor[core.RepackDetail](),
	"core.RepackChapterPlan":     reflect.TypeFor[core.RepackChapterPlan](),
	"core.Memory":                reflect.TypeFor[core.Memory](),
	"core.Preview":               reflect.TypeFor[core.Preview](),
	"core.BindDetail":            reflect.TypeFor[core.BindDetail](),
	"core.RenamePlan":            reflect.TypeFor[core.RenamePlan](),
	"core.RetitleDetail":         reflect.TypeFor[core.RetitleDetail](),
	"core.OriginDetail":          reflect.TypeFor[core.OriginDetail](),
	"core.BackupsDetail":         reflect.TypeFor[core.BackupsDetail](),
	"core.MigrateDetail":         reflect.TypeFor[core.MigrateDetail](),
	"core.SourcesDetail":         reflect.TypeFor[core.SourcesDetail](),
	"core.DismissPickDetail":     reflect.TypeFor[core.DismissPickDetail](),
	"library.Outcome":            reflect.TypeFor[library.Outcome](),
	"health.FixResult":           reflect.TypeFor[health.FixResult](),
	"core.LinkInfo":              reflect.TypeFor[core.LinkInfo](),
	"core.UpgradePlan":           reflect.TypeFor[core.UpgradePlan](),
	"core.JobKind":               reflect.TypeFor[core.JobKind](),
	"core.LinkPick":              reflect.TypeFor[core.LinkPick](),
	"core.JobSettings":           reflect.TypeFor[core.JobSettings](),
	"core.MangaScan":             reflect.TypeFor[core.MangaScan](),
	"core.OpResult":              reflect.TypeFor[core.OpResult](),
	"core.Plan":                  reflect.TypeFor[core.Plan](),
	"core.RenameFolder":          reflect.TypeFor[core.RenameFolder](),
	"core.RenamePreview":         reflect.TypeFor[core.RenamePreview](),
	"core.TemplateProblem":       reflect.TypeFor[core.TemplateProblem](),
	"core.TemplateRef":           reflect.TypeFor[core.TemplateRef](),
	"core.Track":                 reflect.TypeFor[core.Track](),
	"core.TrackerEntry":          reflect.TypeFor[core.TrackerEntry](),
	"core.TrackReq":              reflect.TypeFor[core.TrackReq](),
	"core.TrackSync":             reflect.TypeFor[core.TrackSync](),
	"metadata.ListStatus":        reflect.TypeFor[metadata.ListStatus](),
	"libmangal.ProviderAlias":    reflect.TypeFor[libmangal.ProviderAlias](),
	"libmangal.ProviderSetting":  reflect.TypeFor[libmangal.ProviderSetting](),
	"libmangal.ProviderTraits":   reflect.TypeFor[libmangal.ProviderTraits](),
	"metadata.ScoreChoice":       reflect.TypeFor[metadata.ScoreChoice](),
	"storage.MangaRef":           reflect.TypeFor[storage.MangaRef](),
	"core.Layout":                reflect.TypeFor[core.Layout](),
	"core.LayoutDetail":          reflect.TypeFor[core.LayoutDetail](),
	"core.LayoutManga":           reflect.TypeFor[core.LayoutManga](),
	"core.LayoutMove":            reflect.TypeFor[core.LayoutMove](),
	"core.LayoutVolume":          reflect.TypeFor[core.LayoutVolume](),
	"core.RepackInsert":          reflect.TypeFor[core.RepackInsert](),
	"core.VolumeChapter":         reflect.TypeFor[core.VolumeChapter](),
	"core.VolumeChapterRef":      reflect.TypeFor[core.VolumeChapterRef](),
	"core.MisplacedChapter":      reflect.TypeFor[core.MisplacedChapter](),
	"core.ChapterSources":        reflect.TypeFor[core.ChapterSources](),
	"core.ChapterSource":         reflect.TypeFor[core.ChapterSource](),
	"core.VolumeBook":            reflect.TypeFor[core.VolumeBook](),
	"core.VolumeMake":            reflect.TypeFor[core.VolumeMake](),
	"core.VolumeEntry":           reflect.TypeFor[core.VolumeEntry](),
	"core.VolumeFrom":            reflect.TypeFor[core.VolumeFrom](),
	"core.VolumeList":            reflect.TypeFor[core.VolumeList](),
	"core.ReaderConn":            reflect.TypeFor[core.ReaderConn](),
	"core.ReaderRun":             reflect.TypeFor[core.ReaderRun](),
	"core.ReaderSyncOptions":     reflect.TypeFor[core.ReaderSyncOptions](),
	"core.TrackerReads":          reflect.TypeFor[core.TrackerReads](),
	"core.TrackerReadRun":        reflect.TypeFor[core.TrackerReadRun](),
	"core.TrackerReadOptions":    reflect.TypeFor[core.TrackerReadOptions](),
	"core.TrackerReadSync":       reflect.TypeFor[core.TrackerReadSync](),
	"core.TrackerReadManga":      reflect.TypeFor[core.TrackerReadManga](),
	"core.ReaderSync":            reflect.TypeFor[core.ReaderSync](),
	"core.ReaderManga":           reflect.TypeFor[core.ReaderManga](),
	"core.VolumeTagPlan":         reflect.TypeFor[core.VolumeTagPlan](),
	"core.VolumeTagChange":       reflect.TypeFor[core.VolumeTagChange](),
	"core.VolumeSource":          reflect.TypeFor[core.VolumeSource](),
	"core.SourceVolume":          reflect.TypeFor[core.SourceVolume](),
	"core.VolumeLookup":          reflect.TypeFor[core.VolumeLookup](),
	"storage.VolumeFile":         reflect.TypeFor[storage.VolumeFile](),
	"storage.VolumeInfo":         reflect.TypeFor[storage.VolumeInfo](),
}

// the JSON shape of every x-go-type is the one in testdata/shapes.golden: a renamed field
// or a new JSON tag in storage, library, health or watch changes the API, so it's seen
// here and checked against the spec and the web UI (go test -run Shapes -update rewrites it)
func TestXGoTypeShapes(t *testing.T) {
	spec, err := os.ReadFile("../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range regexp.MustCompile(`(?m)^\s*x-go-type:\s*(\S+)\s*$`).FindAllStringSubmatch(string(spec), -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if _, ok := xGoTypes[name]; !ok {
			t.Errorf("%s: an x-go-type not in xGoTypes", name)
		}
	}
	var sb strings.Builder
	for name := range xGoTypes {
		if !slices.Contains(names, name) {
			t.Errorf("%s: in xGoTypes, not an x-go-type anymore", name)
		}
	}
	for _, name := range names {
		if typ, ok := xGoTypes[name]; ok {
			fmt.Fprintf(&sb, "%s: %s\n", name, shape(typ, map[reflect.Type]bool{}))
		}
	}
	got := sb.String()
	if *update {
		if err := os.WriteFile("testdata/shapes.golden", []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile("testdata/shapes.golden")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for _, l := range gotLines {
			if !slices.Contains(wantLines, l) {
				t.Errorf("new or changed: %s", l)
			}
		}
		for _, l := range wantLines {
			if !slices.Contains(gotLines, l) {
				t.Errorf("gone or changed: %s", l)
			}
		}
	}
}

var (
	marshaler     = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

// shape is t's JSON shape: objects with their fields' names and shapes, a named type
// marshalled by its own method by name.
func shape(t reflect.Type, seen map[reflect.Type]bool) string {
	if t == reflect.TypeFor[time.Time]() {
		return "time"
	}
	if t.Kind() != reflect.Pointer && (t.Implements(marshaler) || reflect.PointerTo(t).Implements(marshaler) ||
		t.Implements(textMarshaler) || reflect.PointerTo(t).Implements(textMarshaler)) {
		return "custom(" + t.String() + ")"
	}
	switch t.Kind() {
	case reflect.Pointer:
		return "*" + shape(t.Elem(), seen)
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return "bytes"
		}
		return "[]" + shape(t.Elem(), seen)
	case reflect.Map:
		return "map[" + t.Key().Kind().String() + "]" + shape(t.Elem(), seen)
	case reflect.Interface:
		return "any"
	case reflect.Struct:
		if seen[t] {
			return t.String()
		}
		seen[t] = true
		defer delete(seen, t)
		var fields []string
		structFields(t, seen, &fields)
		return "{" + strings.Join(fields, ", ") + "}"
	}
	return t.Kind().String()
}

// structFields appends the JSON fields of the struct t (embedded ones inlined).
func structFields(t reflect.Type, seen map[reflect.Type]bool, fields *[]string) {
	for f := range t.Fields() {
		if !f.IsExported() && !f.Anonymous {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		ft := f.Type
		if f.Anonymous && name == "" {
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct && !ft.Implements(marshaler) {
				structFields(ft, seen, fields)
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		if opts != "" {
			name += "," + opts
		}
		*fields = append(*fields, name+" "+shape(f.Type, seen))
	}
}
