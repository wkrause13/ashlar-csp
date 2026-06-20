package api

import (
	"net/http"
	"strconv"
)

const (
	// DefaultPageSize is the default number of items per page
	DefaultPageSize = 50

	// MaxPageSize is the maximum allowed items per page
	MaxPageSize = 100

	// MaxExportSize is the maximum for bulk export operations
	MaxExportSize = 10000

	// MaxSearchQueryLength is the maximum length for search queries
	MaxSearchQueryLength = 500
)

// PaginationConfig holds pagination settings
type PaginationConfig struct {
	DefaultLimit int
	MaxLimit     int
}

// DefaultPaginationConfig returns standard pagination settings
func DefaultPaginationConfig() PaginationConfig {
	return PaginationConfig{
		DefaultLimit: DefaultPageSize,
		MaxLimit:     MaxPageSize,
	}
}

// ParsePagination extracts limit and offset from query parameters
func ParsePagination(r *http.Request, cfg PaginationConfig) (limit, offset int) {
	limit = cfg.DefaultLimit
	offset = 0

	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
			if limit > cfg.MaxLimit {
				limit = cfg.MaxLimit
			}
		}
	}

	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	return limit, offset
}
