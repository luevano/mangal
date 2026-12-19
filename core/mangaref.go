package core

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/storage"
)

// ResolveManga is the library manga id an argument names: its id ("11"), its reference
// ("11/shingeki-no-kyojin": the id decides, the slug may be stale) or its slug alone when
// one manga has it (an error listing them when several do).
func ResolveManga(ctx context.Context, lib Library, arg string) (int64, error) {
	id, _, _ := strings.Cut(arg, "/")
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n, nil
	}
	slug := strings.ToLower(strings.TrimSpace(arg))
	if slug == "" || strings.Contains(slug, "/") {
		return 0, fmt.Errorf("invalid manga id %q", arg)
	}
	list, err := lib.Mangas(ctx, MangasOptions{})
	if err != nil {
		return 0, err
	}
	var found []storage.Manga
	for _, m := range list.Mangas {
		if m.Slug == slug {
			found = append(found, m)
		}
	}
	switch len(found) {
	case 0:
		return 0, &NotFoundError{What: fmt.Sprintf("no library manga with the slug %q (mangal library ls)", slug)}
	case 1:
		return found[0].ID, nil
	}
	refs := make([]string, len(found))
	for i, m := range found {
		refs[i] = fmt.Sprintf("%s (%s)", m.Ref(), m.Title)
	}
	return 0, invalid("%d library mangas have the slug %q, give the id: %s", len(found), slug, strings.Join(refs, ", "))
}
