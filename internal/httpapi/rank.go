package httpapi

import (
	"encoding/json"
	"errors"
	"math"
)

func parseRankJSON(raw json.RawMessage) (present bool, rank *int, err error) {
	if len(raw) == 0 {
		return false, nil, nil
	}
	if string(raw) == "null" {
		return true, nil, nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		if n < 1 {
			return true, nil, errors.New("rank must be at least 1")
		}
		return true, &n, nil
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
		return true, nil, errors.New("rank must be an integer or null")
	}
	n = int(f)
	if n < 1 {
		return true, nil, errors.New("rank must be at least 1")
	}
	return true, &n, nil
}
