package health

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// step is a's kind and its set fields ("relink watch=4 provider=p"), as the tests compare them.
func step(a Action) string {
	parts := []string{a.Kind}
	v := reflect.ValueOf(a)
	for i := 1; i < v.NumField(); i++ {
		if f := v.Field(i); !f.IsZero() {
			name := strings.Split(v.Type().Field(i).Tag.Get("json"), ",")[0]
			val := f.Interface()
			if l, ok := val.(interface{ Len() int }); ok && l.Len() == 0 {
				continue
			}
			parts = append(parts, fmt.Sprintf("%s=%v", name, val))
		}
	}
	return strings.Join(parts, " ")
}

func steps(f Finding) []string {
	var out []string
	for _, a := range f.Fix.Steps {
		out = append(out, step(a))
	}
	return out
}

func hasStep(f Finding, s string) bool { return slices.Contains(steps(f), s) }
