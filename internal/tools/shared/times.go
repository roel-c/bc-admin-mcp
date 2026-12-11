package shared

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// ReadOptionalUnixTime reads an RFC3339 string, a numeric string, or a
// number of Unix seconds, returning 0 when the key is absent.
func ReadOptionalUnixTime(args map[string]any, key string) (int64, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return 0, nil
	}
	switch x := v.(type) {
	case float64:
		if x < 1 || x != math.Trunc(x) {
			return 0, fmt.Errorf("%s must be a positive whole number of Unix seconds", key)
		}
		return int64(x), nil
	case string:
		if x == "" {
			return 0, nil
		}
		if n, err := strconv.ParseInt(x, 10, 64); err == nil {
			if n < 1 {
				return 0, fmt.Errorf("%s must be a positive whole number of Unix seconds", key)
			}
			return n, nil
		}
		t, err := time.Parse(time.RFC3339, x)
		if err != nil {
			return 0, fmt.Errorf("%s must be RFC3339 (e.g. 2026-09-01T00:00:00+00:00) or Unix seconds", key)
		}
		return t.Unix(), nil
	default:
		return 0, fmt.Errorf("%s must be an RFC3339 string or Unix seconds", key)
	}
}
