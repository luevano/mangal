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

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/template"
)

var update = flag.Bool("update", false, "rewrite testdata/shapes.golden")

// xGoTypes are the Go types web/openapi.yaml binds with x-go-type: their JSON is the API's
// without a spec diff.
var xGoTypes = map[string]reflect.Type{
	"core.JobKind":         reflect.TypeFor[core.JobKind](),
	"core.JobSettings":     reflect.TypeFor[core.JobSettings](),
	"core.MangaScan":       reflect.TypeFor[core.MangaScan](),
	"core.OpResult":        reflect.TypeFor[core.OpResult](),
	"core.Plan":            reflect.TypeFor[core.Plan](),
	"core.RenameFolder":    reflect.TypeFor[core.RenameFolder](),
	"core.RenamePreview":   reflect.TypeFor[core.RenamePreview](),
	"core.Track":           reflect.TypeFor[core.Track](),
	"core.TrackerEntry":    reflect.TypeFor[core.TrackerEntry](),
	"core.TrackReq":        reflect.TypeFor[core.TrackReq](),
	"core.TrackSync":       reflect.TypeFor[core.TrackSync](),
	"health.Finding":       reflect.TypeFor[health.Finding](),
	"health.Report":        reflect.TypeFor[health.Report](),
	"library.IDLookupPlan": reflect.TypeFor[library.IDLookupPlan](),
	"library.LinkInfo":     reflect.TypeFor[library.LinkInfo](),
	"library.UpgradePlan":  reflect.TypeFor[library.UpgradePlan](),
	"metadata.ListStatus":  reflect.TypeFor[metadata.ListStatus](),
	"metadata.ScoreChoice": reflect.TypeFor[metadata.ScoreChoice](),
	"storage.Binding":      reflect.TypeFor[storage.Binding](),
	"storage.CheckRun":     reflect.TypeFor[storage.CheckRun](),
	"storage.LinkPick":     reflect.TypeFor[storage.LinkPick](),
	"template.Problem":     reflect.TypeFor[template.Problem](),
	"template.Ref":         reflect.TypeFor[template.Ref](),
	"watch.AddRequest":     reflect.TypeFor[watch.AddRequest](),
	"watch.CheckRequest":   reflect.TypeFor[watch.CheckRequest](),
	"watch.CheckResponse":  reflect.TypeFor[watch.CheckResponse](),
	"watch.HoldRequest":    reflect.TypeFor[watch.HoldRequest](),
	"watch.HoldResult":     reflect.TypeFor[watch.HoldResult](),
	"watch.PatchRequest":   reflect.TypeFor[watch.PatchRequest](),
	"watch.ProviderStatus": reflect.TypeFor[watch.ProviderStatus](),
	"watch.RelinkOptions":  reflect.TypeFor[watch.RelinkOptions](),
	"watch.RemovedRun":     reflect.TypeFor[watch.RemovedRun](),
	"watch.Report":         reflect.TypeFor[watch.Report](),
	"watch.Watch":          reflect.TypeFor[watch.Watch](),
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
