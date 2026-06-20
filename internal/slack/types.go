package slack

import "time"

// Message represents a Slack message from the API
type Message struct {
	Type       string     `json:"type"`
	User       string     `json:"user"`
	Text       string     `json:"text"`
	TS         string     `json:"ts"`
	ThreadTS   string     `json:"thread_ts,omitempty"`
	Channel    string     `json:"channel"`
	ReplyCount int        `json:"reply_count,omitempty"`
	Reactions  []Reaction `json:"reactions,omitempty"`
}

// Reaction represents a Slack reaction
type Reaction struct {
	Name  string   `json:"name"`
	Users []string `json:"users"`
	Count int      `json:"count"`
}

// User represents a Slack user
type User struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	RealName string      `json:"real_name"`
	Profile  UserProfile `json:"profile"`
}

// UserProfile contains user profile details
type UserProfile struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	RealName    string `json:"real_name"`
}

// HistoryOpts contains options for conversation history requests
type HistoryOpts struct {
	Oldest string
	Latest string
	Cursor string
	Limit  int
}

// HistoryResponse is the response from conversations.history
type HistoryResponse struct {
	OK               bool      `json:"ok"`
	Messages         []Message `json:"messages"`
	HasMore          bool      `json:"has_more"`
	ResponseMetadata struct {
		NextCursor string `json:"next_cursor"`
	} `json:"response_metadata"`
	Error string `json:"error,omitempty"`
}

// RepliesResponse is the response from conversations.replies
type RepliesResponse struct {
	OK       bool      `json:"ok"`
	Messages []Message `json:"messages"`
	HasMore  bool      `json:"has_more"`
	Error    string    `json:"error,omitempty"`
}

// UserResponse is the response from users.info
type UserResponse struct {
	OK    bool   `json:"ok"`
	User  User   `json:"user"`
	Error string `json:"error,omitempty"`
}

// ReactionsResponse is the response from reactions.get
type ReactionsResponse struct {
	OK      bool    `json:"ok"`
	Message Message `json:"message"`
	Error   string  `json:"error,omitempty"`
}

// EventWrapper wraps Slack Events API payloads
type EventWrapper struct {
	Token     string `json:"token"`
	TeamID    string `json:"team_id"`
	APIAppID  string `json:"api_app_id"`
	Type      string `json:"type"`
	Challenge string `json:"challenge,omitempty"`
	Event     Event  `json:"event"`
	EventTime int64  `json:"event_time"`
}

// Event represents a Slack event payload
type Event struct {
	Type        string `json:"type"`
	Subtype     string `json:"subtype,omitempty"` // e.g., message_changed, message_deleted, bot_message
	User        string `json:"user"`
	Text        string `json:"text"`
	TS          string `json:"ts"`
	ThreadTS    string `json:"thread_ts,omitempty"`
	Channel     string `json:"channel"`
	ChannelType string `json:"channel_type"`
	EventTS     string `json:"event_ts"`
	// For reaction events
	Reaction string    `json:"reaction,omitempty"`
	ItemUser string    `json:"item_user,omitempty"`
	Item     EventItem `json:"item,omitempty"`
}

// EventItem represents the item a reaction was added to
type EventItem struct {
	Type    string `json:"type"`
	Channel string `json:"channel"`
	TS      string `json:"ts"`
}

// SyncResult contains the results of a sync operation
type SyncResult struct {
	EventsReceived      int
	MessagesProcessed   int
	MessagesSaved       int
	ThreadsTicketed     int
	InteractionsCreated int
	Errors              int
	Duration            time.Duration
}
