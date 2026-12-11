// Package apiconv converts between the domain types and the generated API types
// (web/apiv1) for the pairs that aren't core-owned: X is the domain value as the API
// answers it, XOf the API's value back, both in one file per domain (docs/core.md
// "API wire types"). serve answers with X, core/remote reads with XOf.
package apiconv

import "time"

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func orEmpty[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
