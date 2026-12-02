// Package selector picks mangas and chapters from a list with a selector string, as
// "mangal inline" does with its -m and -c flags.
package selector

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/lithammer/fuzzysearch/fuzzy"
	"github.com/luevano/libmangal/mangadata"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// Error is a selector that's invalid or selects nothing.
type Error struct {
	// What is "manga" or "chapter".
	What     string
	Selector string
	Reason   string
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("invalid %s selector %q", e.What, e.Selector)
	if e.Reason == "" {
		return msg
	}
	return fmt.Sprintf("%s (%s)", msg, e.Reason)
}

// ErrNoChapters is selecting from no chapters, or a number or range that matches none.
var ErrNoChapters = errors.New("no chapters")

var (
	idQueryRegex  = regexp.MustCompile(`(?i)^\s*m((anga)?[-_]?)?id\s*:\s*(.*\S)\s*$`)
	chapterRegex  = regexp.MustCompile(`^(?P<from>(v\d+(\.\d+)?:)?\d+(\.\d+)?)?-(?P<to>(v\d+(\.\d+)?:)?\d+(\.\d+)?)?$`)
	chapterFromID = chapterRegex.SubexpIndex("from")
	chapterToID   = chapterRegex.SubexpIndex("to")
)

// IDQuery returns the id of a query like "mid: <id>" or "manga-id: <id>", the deprecated
// way to give a manga id where a title query goes.
func IDQuery(query string) (string, bool) {
	m := idQueryRegex.FindStringSubmatch(query)
	if m == nil {
		return "", false
	}
	return m[3], true
}

// Mangas returns the indexes of the mangas the selector picks, from a search of query:
// all, first, last, id (a single result of an id query, see IDQuery), exact (title),
// closest (title) or an index. An id query defaults "all" to "id".
func Mangas(sel, query string, mangas []mangadata.Manga) ([]int, error) {
	sel = strings.ReplaceAll(sel, " ", "")
	fail := func(format string, a ...any) ([]int, error) {
		return nil, &Error{What: "manga", Selector: sel, Reason: fmt.Sprintf(format, a...)}
	}

	if _, byID := IDQuery(query); byID && sel != "id" {
		if sel != "all" {
			return fail("query %q is an id query, the selector must be id or all", query)
		}
		sel = "id"
	}
	if len(mangas) == 0 {
		return fail("no mangas")
	}

	switch sel {
	case "all":
		indexes := make([]int, len(mangas))
		for i := range mangas {
			indexes[i] = i
		}
		return indexes, nil
	case "first":
		return []int{0}, nil
	case "last":
		return []int{len(mangas) - 1}, nil
	case "id":
		if len(mangas) > 1 {
			return fail("%d mangas found by id, expected 1", len(mangas))
		}
		return []int{0}, nil
	case "exact":
		for i, m := range mangas {
			if strings.EqualFold(m.Info().Title, query) {
				return []int{i}, nil
			}
		}
		return fail("no manga titled %q", query)
	case "closest":
		index, rank := -1, math.MaxInt
		for i, m := range mangas {
			// the first of the best rank wins
			if r := fuzzy.RankMatchNormalizedFold(query, m.Info().Title); r != -1 && r < rank {
				index, rank = i, r
			}
		}
		if index == -1 {
			return fail("no manga title close to %q", query)
		}
		return []int{index}, nil
	default:
		index, err := strconv.Atoi(sel)
		if err != nil {
			return fail("not a selector or an index")
		}
		if index < 0 || index >= len(mangas) {
			return fail("index out of range (0, %d)", len(mangas)-1)
		}
		return []int{index}, nil
	}
}

// Known is what the library and the read history know of a manga's chapters, for the
// new and unread selectors.
type Known struct {
	// Downloaded are the numbers of the chapters in the library.
	Downloaded []float32
	// Read says if the chapter of the volume (0: none) is read, nil for none read.
	Read func(volume, number float32) bool
}

// Position is where a chapter is: its volume (0: none) and number.
type Position struct{ Volume, Number float32 }

// PositionOf is the chapter's.
func PositionOf(ch mangadata.Chapter) Position {
	p := Position{Number: ch.Info().Number}
	if v := ch.Volume(); v != nil {
		p.Volume = v.Info().Number
	}
	return p
}

// Before says if p comes before q: by volume when both have a different one, else by
// number.
func (p Position) Before(q Position) bool {
	if p.Volume != 0 && q.Volume != 0 && p.Volume != q.Volume {
		return p.Volume < q.Volume
	}
	return p.Number < q.Number
}

// String is its selector: v<volume>:<number>, the number alone without a volume.
func (p Position) String() string {
	if p.Volume == 0 {
		return stringutil.FormatFloat32(p.Number)
	}
	return "v" + stringutil.FormatFloat32(p.Volume) + ":" + stringutil.FormatFloat32(p.Number)
}

// ParsePosition parses a chapter: <number>, or v<volume>:<number> (volume true).
func ParsePosition(s string) (p Position, volume bool, err error) {
	if v, n, ok := strings.Cut(s, ":"); ok && strings.HasPrefix(v, "v") {
		if p.Volume, err = parseNumber(v[1:]); err != nil {
			return p, false, err
		}
		p.Number, err = parseNumber(n)
		return p, true, err
	}
	p.Number, err = parseNumber(s)
	return p, false, err
}

// Lookup gets Known, called only when a selector needs it.
type Lookup func() (Known, error)

// Chapters is ChaptersWith without a Lookup: new and unread are invalid.
func Chapters(sel string, chapters []mangadata.Chapter) ([]mangadata.Chapter, error) {
	return ChaptersWith(sel, chapters, nil)
}

// ChaptersWith returns the chapters the selector picks, in their order: all, first, last,
// a chapter number (v<volume>:<number>: of that volume only), a range of numbers
// ([from]-[to], both included; with volumes, in volume order), @substr@ (titles
// containing substr, any case), new (numbers above the library's last), unread (not in
// the read history) or a comma separated list of those (their union).
func ChaptersWith(sel string, chapters []mangadata.Chapter, lookup Lookup) ([]mangadata.Chapter, error) {
	if lookup != nil {
		lookup = sync.OnceValues(lookup)
	}
	parts := splitList(sel)
	picked := make([]bool, len(chapters))
	found := false
	for _, part := range parts {
		indexes, err := chaptersOf(part, chapters, lookup)
		// a number or range of the list without chapters doesn't fail the others
		if errors.Is(err, ErrNoChapters) && len(parts) > 1 {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, i := range indexes {
			picked[i] = true
			found = true
		}
	}
	if !found {
		if len(chapters) == 0 {
			return nil, ErrNoChapters
		}
		return nil, fmt.Errorf("%w match %q", ErrNoChapters, sel)
	}
	var selected []mangadata.Chapter
	for i, ch := range chapters {
		if picked[i] {
			selected = append(selected, ch)
		}
	}
	return selected, nil
}

// splitList splits the selector at the commas outside of @substr@.
func splitList(sel string) []string {
	var parts []string
	inside, from := false, 0
	for i, r := range sel {
		switch {
		case r == '@':
			inside = !inside
		case r == ',' && !inside:
			parts = append(parts, sel[from:i])
			from = i + 1
		}
	}
	return append(parts, sel[from:])
}

// chaptersOf is the indexes of the chapters a selector without a list picks.
func chaptersOf(sel string, chapters []mangadata.Chapter, lookup Lookup) ([]int, error) {
	if trimmed := strings.TrimSpace(sel); len(trimmed) >= 2 && strings.HasPrefix(trimmed, "@") && strings.HasSuffix(trimmed, "@") {
		return substring(trimmed, chapters)
	}
	sel = strings.ReplaceAll(sel, " ", "")
	fail := func(format string, a ...any) ([]int, error) {
		return nil, &Error{What: "chapter", Selector: sel, Reason: fmt.Sprintf(format, a...)}
	}
	if len(chapters) == 0 {
		return nil, ErrNoChapters
	}

	first, last := chapters[0].Info().Number, chapters[len(chapters)-1].Info().Number
	where := func(keep func(mangadata.Chapter) bool) ([]int, error) {
		var selected []int
		for i, ch := range chapters {
			if keep(ch) {
				selected = append(selected, i)
			}
		}
		if len(selected) == 0 {
			return nil, fmt.Errorf("%w match %q", ErrNoChapters, sel)
		}
		return selected, nil
	}
	always := func(mangadata.Chapter) bool { return true }
	between := func(from, to float32) ([]int, error) {
		return where(func(ch mangadata.Chapter) bool { n := ch.Info().Number; return n >= from && n <= to })
	}

	switch sel {
	case "all":
		return where(always)
	case "first":
		return []int{0}, nil
	case "last":
		return []int{len(chapters) - 1}, nil
	case "new", "unread":
		if lookup == nil {
			return fail("needs the library, not available here")
		}
		known, err := lookup()
		if err != nil {
			return nil, fmt.Errorf("chapter selector %q: %w", sel, err)
		}
		if sel == "unread" {
			return where(func(ch mangadata.Chapter) bool {
				p := PositionOf(ch)
				return known.Read == nil || !known.Read(p.Volume, p.Number)
			})
		}
		if len(known.Downloaded) == 0 {
			return where(always)
		}
		latest := slices.Max(known.Downloaded)
		return where(func(ch mangadata.Chapter) bool { return ch.Info().Number > latest })
	}

	if !strings.Contains(sel, "-") {
		p, volume, err := ParsePosition(sel)
		number := p.Number
		if err != nil {
			return fail("not a selector or a chapter number")
		}
		if volume {
			return where(func(ch mangadata.Chapter) bool { return PositionOf(ch) == p })
		}
		if number < first || number > last {
			return fail("chapter number %s out of range (%s, %s)", stringutil.FormatFloat32(number), stringutil.FormatFloat32(first), stringutil.FormatFloat32(last))
		}
		// more than one chapter can have the number
		return between(number, number)
	}

	m := chapterRegex.FindStringSubmatch(sel)
	if m == nil {
		return fail("not a range")
	}
	fromS, toS := m[chapterFromID], m[chapterToID]
	if fromS == "" && toS == "" {
		return fail("no 'from' or 'to'")
	}
	from, to := first, last
	fromP, fromV, _ := ParsePosition(fromS)
	toP, toV, _ := ParsePosition(toS)
	if fromV || toV {
		return where(func(ch mangadata.Chapter) bool {
			p := PositionOf(ch)
			return (fromS == "" || !p.Before(fromP)) && (toS == "" || !toP.Before(p))
		})
	}
	if fromS != "" {
		from = fromP.Number
	}
	if toS != "" {
		to = toP.Number
	}
	switch {
	case from > last:
		return fail("'from' (%s) greater than the last chapter number (%s)", stringutil.FormatFloat32(from), stringutil.FormatFloat32(last))
	case to > last:
		return fail("'to' (%s) greater than the last chapter number (%s)", stringutil.FormatFloat32(to), stringutil.FormatFloat32(last))
	case from > to:
		return fail("'from' (%s) greater than 'to' (%s)", stringutil.FormatFloat32(from), stringutil.FormatFloat32(to))
	}
	return between(from, to)
}

// substring is the chapters whose title contains the @substr@'s substr, in any case.
func substring(sel string, chapters []mangadata.Chapter) ([]int, error) {
	substr := strings.ToLower(sel[1 : len(sel)-1])
	if strings.TrimSpace(substr) == "" {
		return nil, &Error{What: "chapter", Selector: sel, Reason: "nothing between the @"}
	}
	var selected []int
	for i, ch := range chapters {
		if strings.Contains(strings.ToLower(ch.Info().Title), substr) {
			selected = append(selected, i)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("%w match %q", ErrNoChapters, sel)
	}
	return selected, nil
}

func parseNumber(s string) (float32, error) {
	n, err := strconv.ParseFloat(s, 32)
	return float32(n), err
}
