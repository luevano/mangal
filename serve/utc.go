package serve

import (
	"reflect"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// inUTCMiddleware answers every API time in UTC ("Z"), whatever zone the server's own
// times are in: the frontends show them in display.timezone (GET /v1/auth/me).
func inUTCMiddleware(f apiv1.StrictHandlerFunc, _ string) apiv1.StrictHandlerFunc {
	return func(c *echo.Context, request any) (any, error) {
		response, err := f(c, request)
		if response == nil {
			return response, err
		}
		return inUTC(response), err
	}
}

var timeType = reflect.TypeFor[time.Time]()

// inUTC is v with every time.Time in it (exported fields, pointers, slices, maps,
// interfaces) in UTC. Copies what it changes: v may share memory with the server's state.
func inUTC[T any](v T) T {
	rv := reflect.ValueOf(&v).Elem()
	if out, ok := utcValue(rv); ok {
		rv.Set(out)
	}
	return v
}

// utcValue is a copy of v with its times in UTC, false when it has none (v as it is).
func utcValue(v reflect.Value) (reflect.Value, bool) {
	if !v.IsValid() || !hasTime(v.Type()) {
		return v, false
	}
	switch v.Kind() {
	case reflect.Struct:
		if v.Type() == timeType {
			return reflect.ValueOf(v.Interface().(time.Time).UTC()), true
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		for i := range v.NumField() {
			if !v.Type().Field(i).IsExported() {
				continue
			}
			if f, ok := utcValue(v.Field(i)); ok {
				out.Field(i).Set(f)
			}
		}
		return out, true
	case reflect.Pointer:
		if v.IsNil() {
			return v, false
		}
		elem, ok := utcValue(v.Elem())
		if !ok {
			return v, false
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(elem)
		return out, true
	case reflect.Interface:
		if v.IsNil() {
			return v, false
		}
		elem, ok := utcValue(v.Elem())
		if !ok {
			return v, false
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(elem)
		return out, true
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return v, false
		}
		var out reflect.Value
		if v.Kind() == reflect.Slice {
			out = reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		} else {
			out = reflect.New(v.Type()).Elem()
		}
		reflect.Copy(out, v)
		for i := range v.Len() {
			if e, ok := utcValue(v.Index(i)); ok {
				out.Index(i).Set(e)
			}
		}
		return out, true
	case reflect.Map:
		if v.IsNil() {
			return v, false
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		for it := v.MapRange(); it.Next(); {
			e, ok := utcValue(it.Value())
			if !ok {
				e = it.Value()
			}
			out.SetMapIndex(it.Key(), e)
		}
		return out, true
	}
	return v, false
}

// timeTypes caches hasTime by type.
var timeTypes sync.Map

// hasTime is true when a value of t may hold a time.Time (interfaces may).
func hasTime(t reflect.Type) bool {
	if v, ok := timeTypes.Load(t); ok {
		return v.(bool)
	}
	has := hasTimeIn(t, map[reflect.Type]bool{})
	timeTypes.Store(t, has)
	return has
}

// hasTimeIn is hasTime, seen the types being looked at (a recursive type).
func hasTimeIn(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Interface:
		return true
	case reflect.Struct:
		if t == timeType {
			return true
		}
		for i := range t.NumField() {
			if t.Field(i).IsExported() && hasTimeIn(t.Field(i).Type, seen) {
				return true
			}
		}
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		return hasTimeIn(t.Elem(), seen)
	}
	return false
}
