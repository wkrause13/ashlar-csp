package docs

// ErrorResponse represents a standard API error response
type ErrorResponse struct {
	Error string `json:"error" example:"Resource not found"`
}

// ErrorResponseWithCode represents an API error with an error code
type ErrorResponseWithCode struct {
	Error string `json:"error" example:"AI service unavailable"`
	Code  string `json:"code" example:"AI_UNAVAILABLE"`
}

// PendingUserResponse represents a response for pending users
type PendingUserResponse struct {
	Error   string `json:"error" example:"Account pending approval"`
	Pending bool   `json:"pending" example:"true"`
	Message string `json:"message" example:"Your account is pending admin approval. Please contact an administrator."`
}

// MessageResponse represents a simple message response
type MessageResponse struct {
	Message string `json:"message" example:"Operation successful"`
}

// HealthResponse represents the health check response
type HealthResponse struct {
	Status string `json:"status" example:"ok"`
	Time   string `json:"time" example:"2024-01-15T10:30:00Z"`
}

// PaginatedMeta contains pagination metadata
type PaginatedMeta struct {
	Total  int64 `json:"total" example:"150"`
	Limit  int   `json:"limit" example:"50"`
	Offset int   `json:"offset" example:"0"`
}
