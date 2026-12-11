package shared

import "reflect"

// SetFilters returns only the filters a caller actually set, for echoing in a
// tool response. Zero values (0, "", false, nil, empty slices and maps) are
// dropped, so a list response does not repeat every filter the tool supports.
// A non-nil pointer is kept even when it points at a zero value, so an explicit
// is_flagged=false still shows. The result is never nil.
func SetFilters(filters map[string]any) map[string]any {
	out := make(map[string]any, len(filters))
	for k, v := range filters {
		if isUnsetFilter(v) {
			continue
		}
		out[k] = v
	}
	return out
}

func isUnsetFilter(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Map, reflect.Array:
		return rv.Len() == 0
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	default:
		return rv.IsZero()
	}
}
