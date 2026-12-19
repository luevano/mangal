// Package i18n is mangal's wording dictionary: en.json, shared with the web UI (vue-i18n
// reads the same file). Messages use vue-i18n's syntax, the part both understand: nested
// keys, {name} placeholders, {'x'} literals and "one | other" plurals (docs: ui-decisions.md
// "Wording dictionary").
package i18n

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/nicksnyder/go-i18n/v2/i18n/template"
	"golang.org/x/text/language"
)

//go:embed en.json
var en []byte

type dictionary struct {
	localizer *goi18n.Localizer
	ids       map[string]bool
	// plurals are the ids with "one | other" forms
	plurals map[string]bool
}

var load = sync.OnceValues(func() (*dictionary, error) { return parse(en) })

func parse(file []byte) (*dictionary, error) {
	msgs, err := goi18n.ParseMessageBytes(file, json.Unmarshal)
	if err != nil {
		return nil, fmt.Errorf("parse en.json: %w", err)
	}
	ids, plurals := make(map[string]bool, len(msgs)), map[string]bool{}
	for _, m := range msgs {
		forms := splitPlural(m.Other)
		switch len(forms) {
		case 1:
		case 2:
			m.One, m.Other = forms[0], forms[1]
			plurals[m.ID] = true
		default:
			return nil, fmt.Errorf("%s: plurals are \"one | other\", got %d forms", m.ID, len(forms))
		}
		for _, form := range forms {
			if _, err := parseMessage(form); err != nil {
				return nil, fmt.Errorf("%s: %w", m.ID, err)
			}
		}
		ids[m.ID] = true
	}
	bundle := goi18n.NewBundle(language.English)
	if err := bundle.AddMessages(language.English, msgs...); err != nil {
		return nil, err
	}
	return &dictionary{localizer: goi18n.NewLocalizer(bundle, "en"), ids: ids, plurals: plurals}, nil
}

// Check is an error when en.json doesn't load.
func Check() error {
	_, err := load()
	return err
}

// Has is true when the dictionary has the message id.
func Has(id string) bool {
	d, err := load()
	return err == nil && d.ids[id]
}

// IDs are the dictionary's message ids.
func IDs() []string {
	d, err := load()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(d.ids))
	for id := range d.ids {
		out = append(out, id)
	}
	return out
}

// T is the message id with its {placeholders} filled from args; the id itself when it's
// missing (as vue-i18n does).
func T(id string, args map[string]string) string {
	return localize(id, args, nil)
}

// N is the plural message id for count n ({n} and {count} are n, as in vue-i18n).
func N(id string, n int, args map[string]string) string {
	data := make(map[string]string, len(args)+2)
	for k, v := range args {
		data[k] = v
	}
	data["n"], data["count"] = strconv.Itoa(n), strconv.Itoa(n)
	return localize(id, data, n)
}

// Text is T, or N when args has "n" (the count of a plural message sent as a code: the
// web's tCode does the same). An arg x_code is a message id: rendered with the same args,
// it's the arg x (a label from another layer, e.g. a status).
func Text(id string, args map[string]string) string {
	args = Nested(args)
	if n, err := strconv.Atoi(args["n"]); err == nil {
		return N(id, n, args)
	}
	return T(id, args)
}

// CodeSuffix ends the name of an arg that is a message id (Nested).
const CodeSuffix = "_code"

// Nested are args with each x_code arg rendered as x (Text), args itself when it has none.
func Nested(args map[string]string) map[string]string {
	var out map[string]string
	for k, v := range args {
		name, ok := strings.CutSuffix(k, CodeSuffix)
		if !ok || name == "" || !Has(v) {
			continue
		}
		if out == nil {
			out = make(map[string]string, len(args))
			for k2, v2 := range args {
				out[k2] = v2
			}
		}
		inner := args
		if n, err := strconv.Atoi(args["n"]); err == nil {
			out[name] = N(v, n, inner)
		} else {
			out[name] = T(v, inner)
		}
	}
	if out == nil {
		return args
	}
	return out
}

func localize(id string, args map[string]string, n any) string {
	d, err := load()
	if err != nil {
		return id
	}
	if !d.plurals[id] {
		// a message with one form is the same for any count (as in vue-i18n)
		n = nil
	}
	out, err := d.localizer.Localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: args, PluralCount: n, TemplateParser: parser{}})
	if err != nil {
		return id
	}
	return out
}

// splitPlural splits a message at its | outside {...}.
func splitPlural(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		case '|':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if out == nil {
		return []string{s}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

// parser is go-i18n's template parser for vue-i18n's {name} and {'literal'}.
type parser struct{}

func (parser) Cacheable() bool { return true }

func (parser) Parse(src, _, _ string) (template.ParsedTemplate, error) { return parseMessage(src) }

type piece struct {
	text string
	arg  bool
}

type message []piece

func (m message) Execute(data any) (string, error) {
	args, _ := data.(map[string]string)
	var b strings.Builder
	for _, p := range m {
		if p.arg {
			b.WriteString(args[p.text])
		} else {
			b.WriteString(p.text)
		}
	}
	return b.String(), nil
}

var errSyntax = errors.New("vue-i18n syntax this dictionary doesn't use (only {name}, {'literal'} and one | other)")

func parseMessage(src string) (message, error) {
	var out message
	for src != "" {
		i := strings.IndexAny(src, "{}@|")
		if i < 0 {
			out = append(out, piece{text: src})
			break
		}
		if i > 0 {
			out = append(out, piece{text: src[:i]})
		}
		if src[i] != '{' {
			return nil, fmt.Errorf("%q: %w", src[i:i+1], errSyntax)
		}
		end := strings.IndexByte(src[i:], '}')
		if end < 0 {
			return nil, fmt.Errorf("unclosed {: %w", errSyntax)
		}
		inner := strings.TrimSpace(src[i+1 : i+end])
		switch {
		case len(inner) >= 2 && inner[0] == '\'' && inner[len(inner)-1] == '\'':
			out = append(out, piece{text: inner[1 : len(inner)-1]})
		case isIdent(inner):
			out = append(out, piece{text: inner, arg: true})
		default:
			return nil, fmt.Errorf("{%s}: %w", inner, errSyntax)
		}
		src = src[i+end+1:]
	}
	return out, nil
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// Msg is a text as a message of the dictionary: Code and Args ("n" the plural count), for
// the frontends to render (the web with tCode, Go with String).
type Msg struct {
	Code string            `json:"code"`
	Args map[string]string `json:"args,omitempty"`
}

// String is the message in English (Text).
func (m Msg) String() string { return Text(m.Code, m.Args) }

// Strings are the messages in English.
func Strings(ms []Msg) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.String()
	}
	return out
}
