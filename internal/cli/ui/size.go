package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var sizeUnits = []string{"B", "KiB", "MiB", "GiB", "TiB"}

// FormatSize writes bytes in the largest unit that fits, such as 512MiB or 1.5GiB.
func FormatSize(bytes uint64) string {
	if bytes == 0 {
		return "0"
	}
	value, unit := float64(bytes), 0
	for value >= 1024 && unit < len(sizeUnits)-1 {
		value /= 1024
		unit++
	}
	return strings.TrimSuffix(strconv.FormatFloat(value, 'f', 1, 64), ".0") + sizeUnits[unit]
}

// ParseSize reads plain bytes or a size such as 512MiB, 4GB or 1.5G. Every unit is 1024-based.
func ParseSize(s string) (uint64, error) {
	invalid := fmt.Errorf("invalid size %q: use bytes or a size such as 512MiB or 4GiB", s)

	number := strings.TrimSpace(s)
	unit := ""
	if i := strings.IndexFunc(number, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }); i >= 0 {
		number, unit = number[:i], strings.ToLower(strings.TrimSpace(number[i:]))
	}

	var factor uint64
	switch unit {
	case "", "b":
		factor = 1
	case "k", "kb", "kib":
		factor = 1 << 10
	case "m", "mb", "mib":
		factor = 1 << 20
	case "g", "gb", "gib":
		factor = 1 << 30
	case "t", "tb", "tib":
		factor = 1 << 40
	default:
		return 0, invalid
	}

	// Whole numbers stay exact; only decimals go through a float.
	if whole, err := strconv.ParseUint(number, 10, 64); err == nil {
		if whole > math.MaxUint64/factor {
			return 0, invalid
		}
		return whole * factor, nil
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil || value*float64(factor) >= math.MaxUint64 {
		return 0, invalid
	}
	return uint64(value * float64(factor)), nil
}
