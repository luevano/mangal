package client

import (
	"context"
	"reflect"
	"testing"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
)

func TestKitsuSlugIDs(t *testing.T) {
	al := metadata.ID{Raw: "177168", Code: metadata.IDCodeAnilist, Source: metadata.IDSourceAnilist}
	kt := func(raw string) metadata.ID {
		return metadata.ID{Raw: raw, Code: metadata.IDCodeKitsu, Source: metadata.IDSourceKitsu}
	}
	t.Cleanup(func() { _ = config.Metadata.Kitsu.Enabled.Set(true) })
	if err := config.Metadata.Kitsu.Enabled.Set(false); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		in, out []metadata.ID
	}{
		{"no kitsu link", []metadata.ID{al}, []metadata.ID{al}},
		{"an id stays", []metadata.ID{al, kt("72065")}, []metadata.ID{al, kt("72065")}},
		// kitsu off: the slug can't be looked up, it's dropped rather than linked
		{"a slug goes", []metadata.ID{kt("isekai-metaller"), al}, []metadata.ID{al}},
	} {
		got, err := kitsuSlugIDs(context.Background(), c.in)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if !reflect.DeepEqual(got, c.out) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.out)
		}
	}
}
