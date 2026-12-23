package app

import "errors"

var (
	ErrCacheNotFound = errors.New("cache not found")
	ErrNotCompacted  = errors.New("rows were removed but the cache file was not compacted")
)
