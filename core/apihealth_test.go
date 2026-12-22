package core

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
)

// TestHealthFindingOf: the API's finding says all the finding does, and back.
func TestHealthFindingOf(t *testing.T) {
	f := health.Finding{Check: "M6", Category: health.Metadata, Severity: health.Warning, Subject: health.Subject{Kind: "manga", ID: 1, Name: "B"},
		Message: "m", MessageCode: "c", MessageArgs: map[string]string{"n": "1"}, DismissedItems: 2,
		Details: []string{"d"}, DetailCodes: []i18n.Msg{{Code: "dc", Args: map[string]string{"n": "3"}}},
		Fix:   health.Fix{Steps: []health.Action{{Kind: "scan"}}, Note: "n", NoteCode: "nc", NoteArgs: map[string]string{"a": "b"}, Action: &health.Action{Kind: "merge", Mangas: []int64{1, 2}}},
		Items: []health.Finding{{Check: "M6", Key: "i"}}, Part: "p", Key: "k", Dismissed: true, Network: true, Refs: []storage.MangaRef{{ID: 1, Slug: "b"}}}
	v := reflect.ValueOf(f)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Fatalf("%s isn't set: the test has to cover it", v.Type().Field(i).Name)
		}
	}
	want, _ := json.Marshal(f)
	api := HealthFindingOf(f)
	var got, src map[string]any
	data, _ := json.Marshal(api)
	_ = json.Unmarshal(data, &got)
	_ = json.Unmarshal(want, &src)
	if !reflect.DeepEqual(got, src) {
		t.Errorf("API's:\n%s\nwant:\n%s", data, want)
	}
	if back := api.Health(); !reflect.DeepEqual(back, f) {
		t.Errorf("back:\n%+v\nwant:\n%+v", back, f)
	}
}
