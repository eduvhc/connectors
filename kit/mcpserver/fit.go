package mcpserver

import (
	"encoding/json"
	"sort"
)

type Drop int

const (
	DropBack Drop = iota
	DropFront
)

// Fit keeps as many items as fit in maxBytes of JSON, dropping from the front
// when dropFront is set and from the back otherwise. It is FitBy with a bool.
func Fit[T, R any](items []T, maxBytes int, dropFront bool, build func(kept []T, truncated bool) R) R {
	drop := DropBack
	if dropFront {
		drop = DropFront
	}
	return FitBy(items, maxBytes, drop, build)
}

// FitBy builds a result from items and, when its JSON is over maxBytes, from
// the largest kept run that fits, dropping from the end named by drop. Fitting
// is found by binary search, so build must not get bigger as items are dropped.
func FitBy[T, R any](items []T, maxBytes int, drop Drop, build func(kept []T, truncated bool) R) R {
	if items == nil {
		items = make([]T, 0)
	}
	candidate := build(items, false)
	if fits(candidate, maxBytes) {
		return candidate
	}
	keep := func(count int) []T {
		if drop == DropFront {
			return items[len(items)-count:]
		}
		return items[:count]
	}
	most := sort.Search(len(items), func(count int) bool {
		return !fits(build(keep(count), true), maxBytes)
	}) - 1
	if most < 0 {
		return build(items[:0], len(items) > 0)
	}
	return build(keep(most), true)
}

func fits(value any, maxBytes int) bool {
	encoded, err := json.Marshal(value)
	return err == nil && (maxBytes <= 0 || len(encoded) <= maxBytes)
}

// Limit returns fallback for a value of zero or less and caps the rest at
// maximum when maximum is positive; the fallback is capped too.
func Limit(value, fallback, maximum int) int {
	if value <= 0 {
		value = fallback
	}
	if maximum > 0 && value > maximum {
		return maximum
	}
	return value
}
