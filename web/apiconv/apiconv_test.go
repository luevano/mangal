package apiconv

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// fill sets every exported field of v (a pointer) to a value that isn't the zero one,
// so a field one direction drops shows in the round trip.
func fill(v reflect.Value, depth int) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		fill(v.Elem(), depth)
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			v.Set(reflect.ValueOf(time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)))
			return
		}
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				fill(v.Field(i), depth+1)
			}
		}
	case reflect.String:
		v.SetString("s")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(3)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(2.5)
	case reflect.Slice:
		if depth < 4 {
			s := reflect.MakeSlice(v.Type(), 1, 1)
			fill(s.Index(0), depth+1)
			v.Set(s)
		}
	case reflect.Map:
		if depth < 4 {
			m := reflect.MakeMap(v.Type())
			k, e := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
			fill(k, depth+1)
			fill(e, depth+1)
			m.SetMapIndex(k, e)
			v.Set(m)
		}
	}
}

// diff are the fields of a and b (same struct type) that differ.
func diff(a, b reflect.Value, prefix string) []string {
	if a.Kind() != reflect.Struct || a.Type() == reflect.TypeFor[time.Time]() {
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			return []string{fmt.Sprintf("%s: %v != %v", prefix, a.Interface(), b.Interface())}
		}
		return nil
	}
	var out []string
	for i := range a.NumField() {
		if a.Type().Field(i).IsExported() {
			out = append(out, diff(a.Field(i), b.Field(i), prefix+"."+a.Type().Field(i).Name)...)
		}
	}
	return out
}

// roundTrip checks that a domain value filled in comes back from the API whole, but for
// the fields the API doesn't carry (skip, by name).
func roundTrip[T any](t *testing.T, name string, from func(T) T, adjust func(*T), skip ...string) {
	t.Helper()
	var v T
	fill(reflect.ValueOf(&v), 0)
	if adjust != nil {
		adjust(&v)
	}
	got := from(v)
	for _, d := range diff(reflect.ValueOf(v), reflect.ValueOf(got), name) {
		if !slices.ContainsFunc(skip, func(s string) bool { return len(d) >= len(name+"."+s) && d[:len(name+"."+s)] == name+"."+s }) {
			t.Errorf("lost in the round trip: %s", d)
		}
	}
}

// TestRoundTrip: domain → apiv1 → domain keeps every field the API carries, so a field
// added on one side of a pair and not the other fails here.
func TestRoundTrip(t *testing.T) {
	roundTrip(t, "Manga", func(m storage.Manga) storage.Manga { return LibraryMangaOf(LibraryManga(m, "/lib", true)) },
		func(m *storage.Manga) {
			m.Parent, m.Dir, m.Status = "/lib/p", "d", "releasing"
			m.MetadataIDs = []lmmeta.ID{core.MetadataIDOf("al", "30")}
			m.Sources[0].URL = "https://example.com/m"
		}, "UnsizedVersions")
	// the file's bookkeeping stays on the server
	roundTrip(t, "Download", func(d storage.Download) storage.Download { return DownloadOf(Download(d)) }, nil,
		"ChapterID", "PageFormatMTime", "ByVolume", "Writer", "Recorded", "MetaSchema", "Hash", "MTime", "Changed", "OriginNote")
	roundTrip(t, "Read", func(r storage.Read) storage.Read { return ReadOf(Read(r)) }, nil)
	roundTrip(t, "Notification", func(n storage.Notification) storage.Notification { return NotificationOf(Notification(n)) }, nil)
	roundTrip(t, "Job", func(j core.Job) core.Job { return JobOf(Job(j)) }, func(j *core.Job) { j.Kind, j.Status = 1, 1 })
	roundTrip(t, "Fill", func(f core.FillChapter) core.FillChapter {
		return FillChaptersOf(FillChapters([]core.FillChapter{f}))[0]
	}, nil)
	roundTrip(t, "Provider", func(p libmangal.ProviderInfo) libmangal.ProviderInfo { return ProviderOf(Provider(p)) }, nil)
	roundTrip(t, "Config", func(e core.ConfigEntry) core.ConfigEntry { return ConfigOf(Config(e)) }, nil)
	roundTrip(t, "HealthStatus", func(s health.Status) health.Status { return HealthStatusOf(HealthStatus(s)) },
		func(s *health.Status) { s.Databases[0].Name = "data" })
	roundTrip(t, "CoverList", func(l core.CoverList) core.CoverList { return CoverListOf(CoverList(l)) }, nil)
	roundTrip(t, "CoverFetch", func(f core.CoverFetch) core.CoverFetch { return CoverFetchOf(3, CoverFetch(f)) }, nil)
	// the download as the API has it (Download)
	roundTrip(t, "ChapterDetails", func(d core.ChapterDetails) core.ChapterDetails { return ChapterDetailsOf(ChapterDetails(d)) }, nil, "Download")
	roundTrip(t, "VersionList", func(l core.VersionList) core.VersionList { return VersionListOf(VersionList(l)) }, nil)
	roundTrip(t, "Upscale", func(u core.Upscale) core.Upscale { return *UpscaleOf(Upscale(&u)) }, nil)
	roundTrip(t, "ProcessingInfo", func(i core.ProcessingInfo) core.ProcessingInfo { return ProcessingInfoOf(ProcessingInfo(i)) }, nil)
	roundTrip(t, "ProcessingProfile", func(p core.ProcessingProfile) core.ProcessingProfile {
		return ProcessingProfileOf(ProcessingProfile(p))
	}, nil)
	// a request's bindings are only what's chosen
	roundTrip(t, "Add", func(r core.AddReq) core.AddReq { return AddRequestOf(AddRequest(r, apiv1.ApplyFields{})) }, func(r *core.AddReq) {
		for i := range r.Bindings {
			b := &r.Bindings[i]
			b.Provider, b.MangaID, b.Default, b.Updated = "", "", false, time.Time{}
		}
	})
}
