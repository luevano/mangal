package config

import (
	"fmt"
	"strings"
)

// The cover precedences besides a source order (download.manga.cover_precedence).
const (
	// CoverPinned keeps the active cover.
	CoverPinned = "pinned"
	// CoverNewest makes a new cover the active one.
	CoverNewest = "newest"
	// CoverAnyProvider stands for every provider in a source order.
	CoverAnyProvider = "provider"
)

// ParseCoverPrecedence is a cover precedence normalized: pinned, newest, or a source order
// (comma separated: provider ids, metadata sites, "provider", "custom"), "" for the default.
func ParseCoverPrecedence(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == CoverPinned || s == CoverNewest {
		return s, nil
	}
	var order []string
	for item := range strings.SplitSeq(s, ",") {
		item = strings.TrimSpace(item)
		switch {
		case item == "":
			continue
		case item == CoverPinned || item == CoverNewest:
			return "", fmt.Errorf("cover precedence %q: %s isn't part of a source order", s, item)
		case strings.ContainsAny(item, " \t/\\"):
			return "", fmt.Errorf("cover precedence %q: %q isn't a source", s, item)
		}
		order = append(order, item)
	}
	if len(order) == 0 {
		return "", nil
	}
	return strings.Join(order, ", "), nil
}
