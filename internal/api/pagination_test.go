package api

import (
	"net/http"
	"net/url"
	"testing"
)

func TestParsePagination(t *testing.T) {
	tests := []struct {
		name           string
		query          url.Values
		expectedLimit  int
		expectedOffset int
	}{
		{
			name:           "defaults",
			query:          url.Values{},
			expectedLimit:  50,
			expectedOffset: 0,
		},
		{
			name:           "custom limit",
			query:          url.Values{"limit": {"25"}},
			expectedLimit:  25,
			expectedOffset: 0,
		},
		{
			name:           "custom offset",
			query:          url.Values{"offset": {"100"}},
			expectedLimit:  50,
			expectedOffset: 100,
		},
		{
			name:           "limit over max capped",
			query:          url.Values{"limit": {"500"}},
			expectedLimit:  100,
			expectedOffset: 0,
		},
		{
			name:           "invalid limit uses default",
			query:          url.Values{"limit": {"abc"}},
			expectedLimit:  50,
			expectedOffset: 0,
		},
		{
			name:           "negative offset uses zero",
			query:          url.Values{"offset": {"-5"}},
			expectedLimit:  50,
			expectedOffset: 0,
		},
		{
			name:           "zero limit uses default",
			query:          url.Values{"limit": {"0"}},
			expectedLimit:  50,
			expectedOffset: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &http.Request{URL: &url.URL{RawQuery: tt.query.Encode()}}
			limit, offset := ParsePagination(req, DefaultPaginationConfig())
			if limit != tt.expectedLimit {
				t.Errorf("limit = %d, want %d", limit, tt.expectedLimit)
			}
			if offset != tt.expectedOffset {
				t.Errorf("offset = %d, want %d", offset, tt.expectedOffset)
			}
		})
	}
}
