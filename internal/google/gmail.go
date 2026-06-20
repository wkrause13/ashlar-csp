package google

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/solo-io/customer360/internal/httputil"
)

const (
	gmailAPIBase = "https://gmail.googleapis.com/gmail/v1/users/me"
)

// excludedParticipantEmails lists addresses that, when present as any
// participant (From/To/CC/BCC), cause the email to be dropped from ingestion.
// Matched as a case-insensitive substring of the full address field.
var excludedParticipantEmails = []string{
	"support@solo.io",
	"adpfeedback@adp.com",
}

// GmailClient handles Gmail API operations
type GmailClient struct {
	accessToken     string
	httpClient      *http.Client
	retryableClient *httputil.RetryableClient
}

// NewGmailClient creates a new Gmail API client
func NewGmailClient(accessToken string) *GmailClient {
	httpClient := &http.Client{
		Timeout: 60 * time.Second,
	}
	return &GmailClient{
		accessToken:     accessToken,
		httpClient:      httpClient,
		retryableClient: httputil.NewRetryableClientFromHTTP(httpClient, httputil.DefaultRetryConfig()),
	}
}

// Message represents a Gmail message
type Message struct {
	ID           string       `json:"id"`
	ThreadID     string       `json:"threadId"`
	LabelIDs     []string     `json:"labelIds"`
	Snippet      string       `json:"snippet"`
	HistoryID    string       `json:"historyId"`
	InternalDate string       `json:"internalDate"` // Unix timestamp in ms
	Payload      *MessagePart `json:"payload"`
	Raw          string       `json:"raw,omitempty"`
}

// MessagePart represents a MIME message part
type MessagePart struct {
	PartID   string           `json:"partId"`
	MimeType string           `json:"mimeType"`
	Filename string           `json:"filename"`
	Headers  []Header         `json:"headers"`
	Body     *MessagePartBody `json:"body"`
	Parts    []MessagePart    `json:"parts"`
}

// Header represents a message header
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// MessagePartBody represents the body of a message part
type MessagePartBody struct {
	AttachmentID string `json:"attachmentId"`
	Size         int    `json:"size"`
	Data         string `json:"data"` // Base64 encoded
}

// MessagesListResponse is the response from messages.list
type MessagesListResponse struct {
	Messages           []MessageRef `json:"messages"`
	NextPageToken      string       `json:"nextPageToken"`
	ResultSizeEstimate int          `json:"resultSizeEstimate"`
}

// MessageRef is a minimal message reference
type MessageRef struct {
	ID       string `json:"id"`
	ThreadID string `json:"threadId"`
}

// ProfileResponse is the response from users.getProfile
type ProfileResponse struct {
	EmailAddress  string `json:"emailAddress"`
	MessagesTotal int    `json:"messagesTotal"`
	ThreadsTotal  int    `json:"threadsTotal"`
	HistoryID     string `json:"historyId"`
}

// HistoryListResponse is the response from history.list
type HistoryListResponse struct {
	History       []History `json:"history"`
	NextPageToken string    `json:"nextPageToken"`
	HistoryID     string    `json:"historyId"`
}

// History represents a history record
type History struct {
	ID              string           `json:"id"`
	Messages        []MessageRef     `json:"messages"`
	MessagesAdded   []MessageAdded   `json:"messagesAdded"`
	MessagesDeleted []MessageDeleted `json:"messagesDeleted"`
}

// MessageAdded represents an added message in history
type MessageAdded struct {
	Message MessageRef `json:"message"`
}

// MessageDeleted represents a deleted message in history
type MessageDeleted struct {
	Message MessageRef `json:"message"`
}

// SentMessage is the response from sending a message via Gmail API
type SentMessage struct {
	ID       string   `json:"id"`
	ThreadID string   `json:"threadId"`
	LabelIDs []string `json:"labelIds"`
}

// ParsedEmail contains extracted email data
type ParsedEmail struct {
	MessageID    string
	ThreadID     string
	From         string
	To           []string
	CC           []string
	BCC          []string
	Subject      string
	Snippet      string
	BodyText     string
	BodyHTML     string
	BodyClean    string
	LabelIDs     []string
	ReceivedAt   time.Time
	InternalDate time.Time
	Attachments  []ParsedAttachment
}

// ParsedAttachment represents an extracted email attachment
type ParsedAttachment struct {
	AttachmentID string
	Filename     string
	ContentType  string
	Size         int
	ContentID    string
	Data         []byte
}

// doRequest performs an authenticated request to the Gmail API
func (c *GmailClient) doRequest(ctx context.Context, method, endpoint string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, gmailAPIBase+endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.retryableClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error: %s (status %d)", string(respBody), resp.StatusCode)
	}

	return respBody, nil
}

// GetProfile gets the user's Gmail profile including current historyId
func (c *GmailClient) GetProfile(ctx context.Context) (*ProfileResponse, error) {
	body, err := c.doRequest(ctx, "GET", "/profile", nil)
	if err != nil {
		return nil, err
	}

	var profile ProfileResponse
	if err := json.Unmarshal(body, &profile); err != nil {
		return nil, fmt.Errorf("parsing profile: %w", err)
	}

	return &profile, nil
}

// ListMessages lists messages matching the query
func (c *GmailClient) ListMessages(ctx context.Context, query string, maxResults int, pageToken string) (*MessagesListResponse, error) {
	params := url.Values{}
	if query != "" {
		params.Set("q", query)
	}
	if maxResults > 0 {
		params.Set("maxResults", strconv.Itoa(maxResults))
	}
	if pageToken != "" {
		params.Set("pageToken", pageToken)
	}

	endpoint := "/messages"
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}

	body, err := c.doRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}

	var resp MessagesListResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing messages list: %w", err)
	}

	return &resp, nil
}

// GetMessage gets a full message by ID
func (c *GmailClient) GetMessage(ctx context.Context, messageID string) (*Message, error) {
	endpoint := fmt.Sprintf("/messages/%s?format=full", messageID)

	body, err := c.doRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}

	var msg Message
	if err := json.Unmarshal(body, &msg); err != nil {
		return nil, fmt.Errorf("parsing message: %w", err)
	}

	return &msg, nil
}

// GetAttachment gets an attachment by ID
func (c *GmailClient) GetAttachment(ctx context.Context, messageID, attachmentID string) ([]byte, error) {
	endpoint := fmt.Sprintf("/messages/%s/attachments/%s", messageID, attachmentID)

	body, err := c.doRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}

	var attachmentBody MessagePartBody
	if err := json.Unmarshal(body, &attachmentBody); err != nil {
		return nil, fmt.Errorf("parsing attachment: %w", err)
	}

	data, err := decodeBase64URL(attachmentBody.Data)
	if err != nil {
		return nil, fmt.Errorf("decoding attachment data: %w", err)
	}

	return []byte(data), nil
}

// SendMessage sends an email via the Gmail API.
// The raw parameter must be a base64url-encoded RFC 2822 message.
func (c *GmailClient) SendMessage(ctx context.Context, raw string) (*SentMessage, error) {
	payload := map[string]string{"raw": raw}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshaling send request: %w", err)
	}

	respBody, err := c.doRequest(ctx, "POST", "/messages/send", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	var msg SentMessage
	if err := json.Unmarshal(respBody, &msg); err != nil {
		return nil, fmt.Errorf("parsing send response: %w", err)
	}

	return &msg, nil
}

// ListHistory lists history records since the given historyId
func (c *GmailClient) ListHistory(ctx context.Context, startHistoryID string, pageToken string) (*HistoryListResponse, error) {
	params := url.Values{
		"startHistoryId": {startHistoryID},
		"historyTypes":   {"messageAdded"},
	}
	if pageToken != "" {
		params.Set("pageToken", pageToken)
	}

	endpoint := "/history?" + params.Encode()

	body, err := c.doRequest(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}

	var resp HistoryListResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing history: %w", err)
	}

	return &resp, nil
}

// ParseMessage extracts structured data from a Gmail message
func ParseMessage(msg *Message) (*ParsedEmail, error) {
	email := &ParsedEmail{
		MessageID: msg.ID,
		ThreadID:  msg.ThreadID,
		Snippet:   msg.Snippet,
		LabelIDs:  msg.LabelIDs,
	}

	// Parse internal date (Unix timestamp in milliseconds)
	if msg.InternalDate != "" {
		ms, err := strconv.ParseInt(msg.InternalDate, 10, 64)
		if err == nil {
			email.InternalDate = time.UnixMilli(ms)
			email.ReceivedAt = email.InternalDate
		}
	}

	if msg.Payload == nil {
		return email, nil
	}

	// Extract headers
	for _, h := range msg.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "from":
			email.From = h.Value
		case "to":
			email.To = parseAddressList(h.Value)
		case "cc":
			email.CC = parseAddressList(h.Value)
		case "bcc":
			email.BCC = parseAddressList(h.Value)
		case "subject":
			email.Subject = h.Value
		case "date":
			// Try to parse the date header as fallback
			if t, err := parseEmailDate(h.Value); err == nil && email.ReceivedAt.IsZero() {
				email.ReceivedAt = t
			}
		}
	}

	// Extract body content and attachments by traversing MIME parts
	email.BodyText, email.BodyHTML, email.Attachments = extractContent(msg.Payload)

	// Strip quoted text from body
	email.BodyClean = StripQuotedText(email.BodyText)

	return email, nil
}

// extractContent recursively extracts text/plain, text/html content, and attachments from MIME parts
func extractContent(part *MessagePart) (text, html string, attachments []ParsedAttachment) {
	if part == nil {
		return "", "", nil
	}

	// Helper to extract content ID
	getContentID := func(headers []Header) string {
		for _, h := range headers {
			if strings.EqualFold(h.Name, "Content-ID") {
				return strings.Trim(h.Value, "<>")
			}
		}
		return ""
	}

	// Check if this part is an attachment
	isAttachment := part.Filename != "" || part.Body.AttachmentID != ""

	// If it has data directly (small attachment or inline body)
	if part.Body != nil && part.Body.Data != "" {
		dataStr, _ := decodeBase64URL(part.Body.Data)
		data := []byte(dataStr)

		if isAttachment {
			attachments = append(attachments, ParsedAttachment{
				AttachmentID: part.Body.AttachmentID,
				Filename:     part.Filename,
				ContentType:  part.MimeType,
				Size:         part.Body.Size,
				ContentID:    getContentID(part.Headers),
				Data:         data,
			})
		} else {
			// It's body content
			switch {
			case strings.HasPrefix(part.MimeType, "text/plain"):
				text = dataStr
			case strings.HasPrefix(part.MimeType, "text/html"):
				html = dataStr
			}
		}
	} else if isAttachment && part.Body.AttachmentID != "" {
		// Large attachment reference (no data here, must fetch separately)
		attachments = append(attachments, ParsedAttachment{
			AttachmentID: part.Body.AttachmentID,
			Filename:     part.Filename,
			ContentType:  part.MimeType,
			Size:         part.Body.Size,
			ContentID:    getContentID(part.Headers),
			// Data is nil, needs to be fetched
		})
	}

	// Handle multipart messages
	if strings.HasPrefix(part.MimeType, "multipart/") {
		var textParts, htmlParts []string

		for i := range part.Parts {
			t, h, atts := extractContent(&part.Parts[i])
			if t != "" {
				textParts = append(textParts, t)
			}
			if h != "" {
				htmlParts = append(htmlParts, h)
			}
			attachments = append(attachments, atts...)
		}

		return strings.Join(textParts, "\n"), strings.Join(htmlParts, "\n"), attachments
	}

	return text, html, attachments
}

// decodeBase64URL decodes a base64url encoded string
func decodeBase64URL(s string) (string, error) {
	// Gmail uses URL-safe base64 encoding
	data, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		// Try standard base64 as fallback
		data, err = base64.StdEncoding.DecodeString(s)
		if err != nil {
			return "", err
		}
	}
	return string(data), nil
}

// parseAddressList parses a comma-separated list of email addresses
func parseAddressList(s string) []string {
	if s == "" {
		return nil
	}

	var addresses []string
	// Simple parsing - handles "Name <email>" and "email" formats
	parts := strings.Split(s, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		// Extract email from "Name <email>" format
		if idx := strings.Index(part, "<"); idx != -1 {
			if end := strings.Index(part, ">"); end > idx {
				part = part[idx+1 : end]
			}
		}
		addresses = append(addresses, strings.TrimSpace(part))
	}

	return addresses
}

// parseEmailDate attempts to parse various email date formats
func parseEmailDate(s string) (time.Time, error) {
	formats := []string{
		time.RFC1123Z,
		time.RFC1123,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2 Jan 2006 15:04:05 -0700",
		time.RFC3339,
	}

	for _, format := range formats {
		if t, err := time.Parse(format, s); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("unable to parse date: %s", s)
}

// ExtractDomain extracts the domain from an email address
func ExtractDomain(email string) string {
	// Handle "Name <email@domain.com>" format
	if idx := strings.Index(email, "<"); idx != -1 {
		if end := strings.Index(email, ">"); end > idx {
			email = email[idx+1 : end]
		}
	}

	email = strings.TrimSpace(email)
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return ""
	}

	return strings.ToLower(strings.TrimSpace(parts[1]))
}

// ExtractDomainsFromEmail returns unique domains from the email's from/to/cc fields
// in priority order: from first, then to (in order), then cc (in order). Order is
// deterministic so callers iterating to find a company match get stable results.
func ExtractDomainsFromEmail(email *ParsedEmail) []string {
	seen := make(map[string]struct{})
	var domains []string

	add := func(addr string) {
		d := ExtractDomain(addr)
		if d == "" {
			return
		}
		if _, ok := seen[d]; ok {
			return
		}
		seen[d] = struct{}{}
		domains = append(domains, d)
	}

	add(email.From)
	for _, addr := range email.To {
		add(addr)
	}
	for _, addr := range email.CC {
		add(addr)
	}

	return domains
}

func matchesExcludedParticipant(addr string) bool {
	lowered := strings.ToLower(addr)
	for _, excluded := range excludedParticipantEmails {
		if strings.Contains(lowered, excluded) {
			return true
		}
	}
	return false
}

// ShouldExcludeEmail returns true if the email should be excluded from
// ingestion. Drops messages where any participant matches an entry in
// excludedParticipantEmails (e.g. support@solo.io, adpfeedback@adp.com).
func ShouldExcludeEmail(email *ParsedEmail) bool {
	if matchesExcludedParticipant(email.From) {
		return true
	}
	for _, addr := range email.To {
		if matchesExcludedParticipant(addr) {
			return true
		}
	}
	for _, addr := range email.CC {
		if matchesExcludedParticipant(addr) {
			return true
		}
	}
	for _, addr := range email.BCC {
		if matchesExcludedParticipant(addr) {
			return true
		}
	}
	return false
}

// automatedSenderSubstrings lists local-part substrings that identify
// transactional/system senders. Each entry is checked as a substring of the
// lowercased local-part so suffixes like "no-reply+token@" still match.
var automatedSenderSubstrings = []string{
	"noreply",
	"no-reply",
	"donotreply",
	"do-not-reply",
	"notification",
	"mailer-daemon",
	"bounce",
	"autoreply",
	"auto-reply",
	"automated",
}

// IsAutomatedSender reports whether the address looks like an automated
// vendor/system sender (e.g. notifications@calendly.com,
// no-reply+token@example.com). Callers use this to skip From-domain matching
// so vendor notifications don't get attributed to that vendor's customer
// account.
func IsAutomatedSender(addr string) bool {
	if idx := strings.Index(addr, "<"); idx != -1 {
		if end := strings.Index(addr, ">"); end > idx {
			addr = addr[idx+1 : end]
		}
	}
	addr = strings.ToLower(strings.TrimSpace(addr))
	at := strings.Index(addr, "@")
	if at <= 0 {
		return false
	}
	local := addr[:at]
	for _, sub := range automatedSenderSubstrings {
		if strings.Contains(local, sub) {
			return true
		}
	}
	return false
}
