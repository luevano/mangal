package i18n

import (
	"strings"
	"testing"
)

func TestLoads(t *testing.T) {
	if err := Check(); err != nil {
		t.Fatal(err)
	}
	if len(IDs()) == 0 || !Has("common.cancel") || !Has("glossary.provider.name") {
		t.Fatal("en.json is missing its basics")
	}
}

func TestRender(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{T("common.cancel", nil), "Cancel"},
		{T("pager.range", map[string]string{"from": "1", "to": "50", "total": "120"}), "1–50 of 120"},
		{T("no.such.key", nil), "no.such.key"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestParse(t *testing.T) {
	d, err := parse([]byte(`{"a": {"b": "{n} item | {n} items", "c": "at {'@'} {x}"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !d.ids["a.b"] || !d.ids["a.c"] {
		t.Fatalf("ids %v", d.ids)
	}
	for _, bad := range []string{
		`{"a": "mail @:other"}`,           // linked messages
		`{"a": "x | y | z"}`,              // a zero form
		`{"a": "{0}"}`,                    // list interpolation
		`{"a": "{x"}`,                     // unclosed
		`{"a": {"other": "x", "b": "y"}}`, // a go-i18n reserved key next to others
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestPlural(t *testing.T) {
	d, err := parse([]byte(`{"items": "{n} item | {n} items"}`))
	if err != nil {
		t.Fatal(err)
	}
	old := load
	load = func() (*dictionary, error) { return d, nil }
	defer func() { load = old }()
	if got := N("items", 1, nil); got != "1 item" {
		t.Errorf("got %q", got)
	}
	if got := N("items", 3, nil); !strings.HasPrefix(got, "3 items") {
		t.Errorf("got %q", got)
	}
}

func TestNested(t *testing.T) {
	got := Text("pager.range", map[string]string{"from": "1", "to": "2", "total_code": "common.cancel"})
	if got != "1–2 of Cancel" {
		t.Errorf("got %q", got)
	}
	if args := map[string]string{"a": "b"}; Nested(args)["a"] != "b" {
		t.Error("args without codes changed")
	}
}
