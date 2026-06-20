package agent

import (
	"sync"
)

// Session holds the state for a single agent conversation session.
// It manages user context and caches search results for multi-turn conversations.
type Session struct {
	// mu protects all session state
	mu sync.RWMutex

	// UserID is the authenticated user's ID for "my accounts" queries
	UserID string

	// UserName is the authenticated user's name for CSM filtering
	UserName string

	// ViewID is the active view filter (if any)
	ViewID string

	// ViewName is the name of the active view (for display)
	ViewName string

	// LastSearchResults caches the most recent search results for select_accounts
	// Key is account ID, value is the search result data
	LastSearchResults map[string]map[string]any

	// LastSearchOrder preserves the order of search results
	LastSearchOrder []string

	// FilterContext holds the current page-level filter context
	FilterContext *FilterContext
}

// NewSession creates a new empty session
func NewSession() *Session {
	return &Session{
		LastSearchResults: make(map[string]map[string]any),
		LastSearchOrder:   make([]string, 0),
	}
}

// SetUserContext sets the user context for "my accounts" queries
func (s *Session) SetUserContext(userID, userName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.UserID = userID
	s.UserName = userName
}

// GetUserContext returns the current user context
func (s *Session) GetUserContext() (userID, userName string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.UserID, s.UserName
}

// SetView sets the active view filter
func (s *Session) SetView(viewID, viewName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ViewID = viewID
	s.ViewName = viewName
}

// GetView returns the current view context
func (s *Session) GetView() (viewID, viewName string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ViewID, s.ViewName
}

// SetFilterContext sets the page-level filter context
func (s *Session) SetFilterContext(ctx *FilterContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.FilterContext = ctx
}

// GetFilterContext returns the current filter context
func (s *Session) GetFilterContext() *FilterContext {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.FilterContext
}

// CacheSearchResult adds a search result to the cache
func (s *Session) CacheSearchResult(accountID string, result map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Add to map
	s.LastSearchResults[accountID] = result

	// Add to order list if not already present
	for _, id := range s.LastSearchOrder {
		if id == accountID {
			return
		}
	}
	s.LastSearchOrder = append(s.LastSearchOrder, accountID)
}

// CacheSearchResults replaces the entire search cache with new results
func (s *Session) CacheSearchResults(results []map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Clear existing cache
	s.LastSearchResults = make(map[string]map[string]any)
	s.LastSearchOrder = make([]string, 0, len(results))

	// Populate with new results
	for _, result := range results {
		if id, ok := result["id"].(string); ok && id != "" {
			s.LastSearchResults[id] = result
			s.LastSearchOrder = append(s.LastSearchOrder, id)
		}
	}
}

// GetCachedResult retrieves a cached search result by account ID
func (s *Session) GetCachedResult(accountID string) (map[string]any, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result, ok := s.LastSearchResults[accountID]
	return result, ok
}

// GetCachedResults returns all cached search results in order
func (s *Session) GetCachedResults() []map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()

	results := make([]map[string]any, 0, len(s.LastSearchOrder))
	for _, id := range s.LastSearchOrder {
		if result, ok := s.LastSearchResults[id]; ok {
			results = append(results, result)
		}
	}
	return results
}

// ClearSearchCache clears the search results cache
func (s *Session) ClearSearchCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastSearchResults = make(map[string]map[string]any)
	s.LastSearchOrder = make([]string, 0)
}

// HasSearchCache returns true if there are cached search results
func (s *Session) HasSearchCache() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.LastSearchResults) > 0
}

// Clone creates a deep copy of the session
func (s *Session) Clone() *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	clone := &Session{
		UserID:            s.UserID,
		UserName:          s.UserName,
		ViewID:            s.ViewID,
		ViewName:          s.ViewName,
		LastSearchResults: make(map[string]map[string]any, len(s.LastSearchResults)),
		LastSearchOrder:   make([]string, len(s.LastSearchOrder)),
		FilterContext:     s.FilterContext,
	}

	// Deep copy search results
	for k, v := range s.LastSearchResults {
		resultCopy := make(map[string]any, len(v))
		for rk, rv := range v {
			resultCopy[rk] = rv
		}
		clone.LastSearchResults[k] = resultCopy
	}

	copy(clone.LastSearchOrder, s.LastSearchOrder)

	return clone
}
