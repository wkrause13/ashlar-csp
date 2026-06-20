package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genai"
)

const (
	// GeminiModel is the default Gemini model (used for summarization, sentiment)
	GeminiModel = "gemini-3-flash-preview"
	// GeminiProModel is the Gemini model used for AI chat
	GeminiProModel = "gemini-3.5-flash"
	// GeminiLocation for the model endpoint (global for Gemini 3)
	GeminiLocation = "global"

	defaultGeminiChatMaxOutputTokens int32 = 8192
)

// GeminiClient interfaces with Vertex AI for Gemini chat completions
type GeminiClient struct {
	client *genai.Client
	model  string
}

// NewGeminiClient creates a new Vertex AI Gemini client using the google.golang.org/genai SDK
// Uses Application Default Credentials for authentication.
// The model parameter defaults to GeminiModel (flash) if empty.
func NewGeminiClient(ctx context.Context, projectID string, model string) (*GeminiClient, error) {
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  projectID,
		Location: GeminiLocation,
	})
	if err != nil {
		return nil, fmt.Errorf("creating genai client: %w", err)
	}

	if model == "" {
		model = GeminiModel
	}

	return &GeminiClient{
		client: client,
		model:  model,
	}, nil
}

func buildGeminiTextConfig(model string, maxOutputTokens int32) *genai.GenerateContentConfig {
	if maxOutputTokens <= 0 {
		maxOutputTokens = defaultGeminiChatMaxOutputTokens
	}

	config := &genai.GenerateContentConfig{
		Temperature:     genai.Ptr(float32(0.7)),
		MaxOutputTokens: maxOutputTokens,
		TopP:            genai.Ptr(float32(0.95)),
	}
	if supportsGeminiThinkingLevel(model) {
		config.ThinkingConfig = &genai.ThinkingConfig{
			ThinkingLevel: genai.ThinkingLevelLow,
		}
	}

	return config
}

func supportsGeminiThinkingLevel(model string) bool {
	return strings.HasPrefix(strings.ToLower(model), "gemini-3")
}

// Chat sends a message to Gemini and returns the response
// Note: ChatMessage and ChatResult types are defined in claude.go
func (c *GeminiClient) Chat(ctx context.Context, systemPrompt string, messages []ChatMessage) (*ChatResult, error) {
	// Build contents
	var contents []*genai.Content
	for _, msg := range messages {
		contents = append(contents, genai.NewContentFromText(msg.Content, genai.Role(msg.Role)))
	}

	// Build config
	config := buildGeminiTextConfig(c.model, defaultGeminiChatMaxOutputTokens)

	// Add system instruction if provided
	if systemPrompt != "" {
		config.SystemInstruction = genai.NewContentFromText(systemPrompt, genai.RoleUser)
	}

	// Call Gemini
	resp, err := c.client.Models.GenerateContent(ctx, c.model, contents, config)
	if err != nil {
		return nil, fmt.Errorf("generating content: %w", err)
	}

	// Extract text from response
	var responseBuilder strings.Builder
	var finishReason string

	if len(resp.Candidates) > 0 {
		candidate := resp.Candidates[0]
		if candidate.Content != nil {
			for _, part := range candidate.Content.Parts {
				if part.Text != "" {
					responseBuilder.WriteString(part.Text)
				}
			}
		}
		finishReason = string(candidate.FinishReason)
	}

	result := &ChatResult{
		Response:     responseBuilder.String(),
		FinishReason: finishReason,
	}

	if resp.UsageMetadata != nil {
		result.PromptTokens = int(resp.UsageMetadata.PromptTokenCount)
		result.CompletionTokens = int(resp.UsageMetadata.CandidatesTokenCount)
		result.TotalTokens = int(resp.UsageMetadata.TotalTokenCount)
		result.ThoughtTokens = int(resp.UsageMetadata.ThoughtsTokenCount)
	}

	return result, nil
}

// GeminiTool represents a Gemini function declaration
type GeminiTool struct {
	Name        string
	Description string
	Parameters  map[string]interface{}
}

// GeminiFunctionCall represents a function call from Gemini
type GeminiFunctionCall struct {
	ID   string
	Name string
	Args map[string]interface{}
}

// GeminiFunctionResponse represents a function response to Gemini
type GeminiFunctionResponse struct {
	Name     string
	Response map[string]interface{}
}

// ChatWithToolsRequest contains all parameters for a tool-enabled chat
type GeminiChatWithToolsRequest struct {
	SystemPrompt string
	Contents     []*genai.Content
	Tools        []GeminiTool
	MaxTokens    int
}

// ChatWithTools sends a message to Gemini with tool definitions and returns the response
func (c *GeminiClient) ChatWithTools(ctx context.Context, req GeminiChatWithToolsRequest) (*ChatResult, []GeminiFunctionCall, []*genai.Content, error) {
	// Build config
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	maxOutputTokens := int32(maxTokens) // #nosec G115 -- maxTokens is controlled internally, won't overflow

	config := buildGeminiTextConfig(c.model, maxOutputTokens)

	// Add system instruction if provided
	if req.SystemPrompt != "" {
		config.SystemInstruction = genai.NewContentFromText(req.SystemPrompt, genai.RoleUser)
	}

	// Convert tools to Gemini format
	if len(req.Tools) > 0 {
		var funcDecls []*genai.FunctionDeclaration
		for _, t := range req.Tools {
			funcDecl := &genai.FunctionDeclaration{
				Name:        t.Name,
				Description: t.Description,
			}
			if t.Parameters != nil {
				funcDecl.Parameters = convertToSchema(t.Parameters)
			}
			funcDecls = append(funcDecls, funcDecl)
		}
		config.Tools = []*genai.Tool{
			{FunctionDeclarations: funcDecls},
		}
	}

	// Call Gemini
	resp, err := c.client.Models.GenerateContent(ctx, c.model, req.Contents, config)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("generating content: %w", err)
	}

	// Extract text and function calls from response
	var responseBuilder strings.Builder
	var functionCalls []GeminiFunctionCall
	var finishReason string

	if len(resp.Candidates) > 0 {
		candidate := resp.Candidates[0]
		if candidate.Content != nil {
			for _, part := range candidate.Content.Parts {
				if part.Text != "" {
					responseBuilder.WriteString(part.Text)
				}
				if part.FunctionCall != nil {
					functionCalls = append(functionCalls, GeminiFunctionCall{
						ID:   part.FunctionCall.ID,
						Name: part.FunctionCall.Name,
						Args: part.FunctionCall.Args,
					})
				}
			}
		}
		finishReason = string(candidate.FinishReason)
	}

	result := &ChatResult{
		Response:     responseBuilder.String(),
		FinishReason: finishReason,
	}

	if resp.UsageMetadata != nil {
		result.PromptTokens = int(resp.UsageMetadata.PromptTokenCount)
		result.CompletionTokens = int(resp.UsageMetadata.CandidatesTokenCount)
		result.TotalTokens = int(resp.UsageMetadata.TotalTokenCount)
		result.ThoughtTokens = int(resp.UsageMetadata.ThoughtsTokenCount)
	}

	// Return the content for building the message history
	var responseContent []*genai.Content
	if len(resp.Candidates) > 0 && resp.Candidates[0].Content != nil {
		responseContent = []*genai.Content{resp.Candidates[0].Content}
	}

	return result, functionCalls, responseContent, nil
}

// BuildGeminiFunctionResponseContent builds a content block with function responses
func BuildGeminiFunctionResponseContent(responses []GeminiFunctionResponse) *genai.Content {
	var parts []*genai.Part
	for _, r := range responses {
		parts = append(parts, &genai.Part{
			FunctionResponse: &genai.FunctionResponse{
				Name:     r.Name,
				Response: r.Response,
			},
		})
	}
	return &genai.Content{
		Role:  "user",
		Parts: parts,
	}
}

// BuildGeminiUserContent builds a user content block from text
func BuildGeminiUserContent(text string) *genai.Content {
	return genai.NewContentFromText(text, genai.RoleUser)
}

// BuildGeminiModelContent builds a model/assistant content block from text
func BuildGeminiModelContent(text string) *genai.Content {
	return genai.NewContentFromText(text, genai.RoleModel)
}

// GeminiContent is an alias for genai.Content for use in other packages
type GeminiContent = genai.Content

// convertToSchema converts a map to a Gemini Schema
func convertToSchema(params map[string]interface{}) *genai.Schema {
	schema := &genai.Schema{
		Type: genai.TypeObject,
	}

	if props, ok := params["properties"].(map[string]interface{}); ok {
		schema.Properties = make(map[string]*genai.Schema)
		for name, propDef := range props {
			if propMap, ok := propDef.(map[string]interface{}); ok {
				schema.Properties[name] = convertPropertyToSchema(propMap)
			}
		}
	}

	if required, ok := params["required"].([]interface{}); ok {
		for _, r := range required {
			if s, ok := r.(string); ok {
				schema.Required = append(schema.Required, s)
			}
		}
	}

	return schema
}

// convertPropertyToSchema converts a property definition to a Gemini Schema
func convertPropertyToSchema(propMap map[string]interface{}) *genai.Schema {
	schema := &genai.Schema{}

	if t, ok := propMap["type"].(string); ok {
		switch t {
		case "string":
			schema.Type = genai.TypeString
		case "integer":
			schema.Type = genai.TypeInteger
		case "number":
			schema.Type = genai.TypeNumber
		case "boolean":
			schema.Type = genai.TypeBoolean
		case "array":
			schema.Type = genai.TypeArray
			if items, ok := propMap["items"].(map[string]interface{}); ok {
				schema.Items = convertPropertyToSchema(items)
			}
		case "object":
			schema.Type = genai.TypeObject
		}
	}

	if desc, ok := propMap["description"].(string); ok {
		schema.Description = desc
	}

	if enum, ok := propMap["enum"].([]interface{}); ok {
		for _, e := range enum {
			if s, ok := e.(string); ok {
				schema.Enum = append(schema.Enum, s)
			}
		}
	}

	return schema
}

// ConvertClaudeToolsToGemini converts Claude tool definitions to Gemini format
func ConvertClaudeToolsToGemini(claudeTools []Tool) []GeminiTool {
	var geminiTools []GeminiTool
	for _, t := range claudeTools {
		var params map[string]interface{}
		if err := json.Unmarshal(t.InputSchema, &params); err == nil {
			geminiTools = append(geminiTools, GeminiTool{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			})
		}
	}
	return geminiTools
}

// ChatWithSchemaOptions configures ChatWithSchema behavior
type ChatWithSchemaOptions struct {
	// MaxOutputTokens limits response size. Default: 8192.
	// For compact JSON responses like sentiment, use 512-1024.
	MaxOutputTokens int32
}

// buildChatWithSchemaConfig creates the configuration for ChatWithSchema
func buildChatWithSchemaConfig(responseSchema *genai.Schema, opts ...ChatWithSchemaOptions) *genai.GenerateContentConfig {
	// Determine max output tokens
	maxOutputTokens := int32(8192) // Default reduced from 65536 to 8192 to prevent runaways
	if len(opts) > 0 && opts[0].MaxOutputTokens > 0 {
		maxOutputTokens = opts[0].MaxOutputTokens
	}

	return &genai.GenerateContentConfig{
		Temperature:      genai.Ptr(float32(0.3)), // Lower temp for structured output
		MaxOutputTokens:  maxOutputTokens,
		TopP:             genai.Ptr(float32(0.95)),
		ResponseMIMEType: "application/json",
		ResponseSchema:   responseSchema,
	}
}

// ChatWithSchema sends a message to Gemini with a response schema for enforced JSON output
// This is more reliable than prompt-based JSON as the API enforces the schema
func (c *GeminiClient) ChatWithSchema(ctx context.Context, systemPrompt string, messages []ChatMessage, responseSchema *genai.Schema, opts ...ChatWithSchemaOptions) (*ChatResult, error) {
	// Build contents
	var contents []*genai.Content
	for _, msg := range messages {
		contents = append(contents, genai.NewContentFromText(msg.Content, genai.Role(msg.Role)))
	}

	// Build config with response schema
	config := buildChatWithSchemaConfig(responseSchema, opts...)

	// Add system instruction if provided
	if systemPrompt != "" {
		config.SystemInstruction = genai.NewContentFromText(systemPrompt, genai.RoleUser)
	}

	// Call Gemini
	resp, err := c.client.Models.GenerateContent(ctx, c.model, contents, config)
	if err != nil {
		return nil, fmt.Errorf("generating content: %w", err)
	}

	// Extract text from response
	var responseBuilder strings.Builder
	var finishReason string

	if len(resp.Candidates) > 0 {
		candidate := resp.Candidates[0]
		if candidate.Content != nil {
			for _, part := range candidate.Content.Parts {
				if part.Text != "" {
					responseBuilder.WriteString(part.Text)
				}
			}
		}
		finishReason = string(candidate.FinishReason)
	}

	result := &ChatResult{
		Response:     responseBuilder.String(),
		FinishReason: finishReason,
	}

	if resp.UsageMetadata != nil {
		result.PromptTokens = int(resp.UsageMetadata.PromptTokenCount)
		result.CompletionTokens = int(resp.UsageMetadata.CandidatesTokenCount)
		result.TotalTokens = int(resp.UsageMetadata.TotalTokenCount)
		result.ThoughtTokens = int(resp.UsageMetadata.ThoughtsTokenCount)
	}

	return result, nil
}

// SentimentSchema returns the JSON schema for sentiment analysis output (legacy v1/v2)
func SentimentSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"score": {
				Type:        genai.TypeNumber,
				Description: "Sentiment score from -1 (very negative) to +1 (very positive)",
			},
			"label": {
				Type:        genai.TypeString,
				Description: "Sentiment label",
				Enum:        []string{"negative", "neutral", "positive"},
			},
			"quote": {
				Type:        genai.TypeString,
				Description: "Verbatim quote from the text that best represents the sentiment",
			},
			"quote_start": {
				Type:        genai.TypeInteger,
				Description: "0-based character offset where the quote starts in the input text",
			},
			"quote_end": {
				Type:        genai.TypeInteger,
				Description: "Character offset where the quote ends (exclusive) in the input text",
			},
			"language": {
				Type:        genai.TypeString,
				Description: "BCP-47 language code of the text (e.g., 'en', 'es', 'fr')",
			},
		},
		Required: []string{"score", "label", "quote", "quote_start", "quote_end"},
	}
}

// SentimentSchemaV3 returns the JSON schema for speaker-aware sentiment analysis (v3)
// This schema supports segment-based evidence and external-only sentiment fields.
func SentimentSchemaV3() *genai.Schema {
	// Helper for nullable pointer
	boolPtr := func(b bool) *bool { return &b }
	int64Ptr := func(i int64) *int64 { return &i }

	evidenceSchema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"segment_index": {
				Type:        genai.TypeInteger,
				Description: "Index of the segment this evidence references",
			},
			"excerpt": {
				Type:        genai.TypeString,
				Description: "Brief excerpt or description of what makes this segment significant",
			},
		},
		Required: []string{"segment_index", "excerpt"},
	}

	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"score": {
				Type:        genai.TypeNumber,
				Description: "Overall sentiment score from -1 (very negative) to +1 (very positive)",
			},
			"label": {
				Type:        genai.TypeString,
				Description: "Overall sentiment label",
				Enum:        []string{"negative", "neutral", "positive"},
			},
			"confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in the overall sentiment assessment from 0 to 1",
			},
			"evidence": {
				Type:        genai.TypeArray,
				Description: "Top 3 segment references supporting the overall sentiment (most significant only)",
				Items:       evidenceSchema,
				MaxItems:    int64Ptr(3),
			},
			"external_score": {
				Type:        genai.TypeNumber,
				Description: "Sentiment score for EXTERNAL speakers only (-1 to +1), null if no external speakers",
				Nullable:    boolPtr(true),
			},
			"external_label": {
				Type:        genai.TypeString,
				Description: "Sentiment label for external speakers",
				Enum:        []string{"negative", "neutral", "positive"},
				Nullable:    boolPtr(true),
			},
			"external_confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in the external sentiment assessment (0 to 1)",
				Nullable:    boolPtr(true),
			},
			"external_evidence": {
				Type:        genai.TypeArray,
				Description: "Top 3 segment references supporting the external sentiment (most significant only)",
				Items:       evidenceSchema,
				MaxItems:    int64Ptr(3),
				Nullable:    boolPtr(true),
			},
			"language": {
				Type:        genai.TypeString,
				Description: "BCP-47 language code of the text (e.g., 'en', 'es', 'fr')",
			},
			"schema_version": {
				Type:        genai.TypeString,
				Description: "Schema version identifier",
			},
		},
		Required: []string{"score", "label", "confidence", "language", "schema_version"},
	}
}

// SentimentSchemaV4 returns the JSON schema for enhanced Zendesk sentiment analysis (v4)
// This schema extends V3 with severity scoring and affect strength fields.
// Note: Evidence arrays removed in favor of single quote field to reduce output size.
func SentimentSchemaV4() *genai.Schema {
	// Helper for nullable pointer
	boolPtr := func(b bool) *bool { return &b }

	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			// Core sentiment fields
			"score": {
				Type:        genai.TypeNumber,
				Description: "Overall sentiment score from -1 (very negative) to +1 (very positive)",
			},
			"label": {
				Type:        genai.TypeString,
				Description: "Overall sentiment label",
				Enum:        []string{"negative", "neutral", "positive"},
			},
			"confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in the overall sentiment assessment from 0 to 1",
			},
			"quote": {
				Type:        genai.TypeString,
				Description: "Single most representative quote from the text (max 100 chars)",
			},
			// External sentiment (nullable)
			"external_score": {
				Type:        genai.TypeNumber,
				Description: "Sentiment score for CUSTOMER speakers only (-1 to +1), null if no customer speakers",
				Nullable:    boolPtr(true),
			},
			"external_label": {
				Type:        genai.TypeString,
				Description: "Sentiment label for customer speakers",
				Enum:        []string{"negative", "neutral", "positive"},
				Nullable:    boolPtr(true),
			},
			"external_confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in the customer sentiment assessment (0 to 1)",
				Nullable:    boolPtr(true),
			},
			// Severity scoring
			"severity_score": {
				Type:        genai.TypeNumber,
				Description: "Issue severity score from 0 (low) to 1 (critical), independent of sentiment",
			},
			"severity_label": {
				Type:        genai.TypeString,
				Description: "Severity classification label",
				Enum:        []string{"low", "medium", "high", "critical"},
			},
			"severity_confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in the severity assessment from 0 to 1",
			},
			// Affect strength
			"affect_strength": {
				Type:        genai.TypeNumber,
				Description: "Emotional intensity from 0 (calm) to 1 (intense), independent of positive/negative",
			},
			"affect_label": {
				Type:        genai.TypeString,
				Description: "Affect intensity label",
				Enum:        []string{"calm", "moderate", "intense"},
			},
			// Common fields
			"language": {
				Type:        genai.TypeString,
				Description: "BCP-47 language code of the text (e.g., 'en', 'es', 'fr')",
			},
			"schema_version": {
				Type:        genai.TypeString,
				Description: "Schema version identifier",
			},
		},
		Required: []string{
			"score", "label", "confidence", "quote",
			"severity_score", "severity_label", "severity_confidence",
			"affect_strength", "affect_label",
			"language", "schema_version",
		},
	}
}

// SentimentSchemaV5 returns the JSON schema for sentiment with churn risk detection (v5)
// Adds churn risk fields for competitive threat detection.
func SentimentSchemaV5() *genai.Schema {
	boolPtr := func(b bool) *bool { return &b }

	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			// Core sentiment fields
			"score": {
				Type:        genai.TypeNumber,
				Description: "Overall sentiment score from -1 (very negative) to +1 (very positive)",
			},
			"label": {
				Type:        genai.TypeString,
				Description: "Overall sentiment label",
				Enum:        []string{"negative", "neutral", "positive"},
			},
			"confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in the overall sentiment assessment from 0 to 1",
			},
			"quote": {
				Type:        genai.TypeString,
				Description: "Single most representative quote from the text (max 100 chars)",
			},
			// External sentiment (nullable)
			"external_score": {
				Type:        genai.TypeNumber,
				Description: "Sentiment score for CUSTOMER speakers only (-1 to +1)",
				Nullable:    boolPtr(true),
			},
			"external_label": {
				Type:        genai.TypeString,
				Description: "Sentiment label for customer speakers",
				Enum:        []string{"negative", "neutral", "positive"},
				Nullable:    boolPtr(true),
			},
			"external_confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in the customer sentiment assessment (0 to 1)",
				Nullable:    boolPtr(true),
			},
			// Severity scoring
			"severity_score": {
				Type:        genai.TypeNumber,
				Description: "Issue severity from 0 (low) to 1 (critical)",
			},
			"severity_label": {
				Type:        genai.TypeString,
				Description: "Severity classification",
				Enum:        []string{"low", "medium", "high", "critical"},
			},
			"severity_confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in severity assessment (0 to 1)",
			},
			// Affect strength
			"affect_strength": {
				Type:        genai.TypeNumber,
				Description: "Emotional intensity from 0 (calm) to 1 (intense)",
			},
			"affect_label": {
				Type:        genai.TypeString,
				Description: "Affect classification",
				Enum:        []string{"calm", "moderate", "intense"},
			},
			// Churn risk detection (NEW in v5)
			"churn_risk_score": {
				Type:        genai.TypeNumber,
				Description: "Churn risk from 0 (none) to 1 (critical), based on competitive signals",
			},
			"churn_risk_label": {
				Type:        genai.TypeString,
				Description: "Churn risk classification",
				Enum:        []string{"none", "low", "elevated", "high", "critical"},
			},
			"churn_risk_confidence": {
				Type:        genai.TypeNumber,
				Description: "Confidence in churn risk assessment (0 to 1)",
			},
			"churn_signals": {
				Type:        genai.TypeArray,
				Description: "Array of detected signal types",
				Items: &genai.Schema{
					Type: genai.TypeString,
					Enum: []string{"competitor_preference", "formal_evaluation", "transition_planning", "short_renewal", "pricing_complaint"},
				},
			},
			"competitors_mentioned": {
				Type:        genai.TypeArray,
				Description: "Specific competitor names mentioned",
				Items:       &genai.Schema{Type: genai.TypeString},
			},
			"churn_evidence_quote": {
				Type:        genai.TypeString,
				Description: "Key quote demonstrating churn risk (max 100 chars)",
			},
			// Language
			"language": {
				Type:        genai.TypeString,
				Description: "BCP-47 language code",
			},
			"schema_version": {
				Type:        genai.TypeString,
				Description: "Schema version identifier",
			},
		},
		Required: []string{
			// Core sentiment (from V4)
			"score", "label", "confidence", "quote",
			// Severity (from V4)
			"severity_score", "severity_label", "severity_confidence",
			// Affect (from V4)
			"affect_strength", "affect_label",
			// Churn risk (new in V5)
			"churn_risk_score", "churn_risk_label", "churn_risk_confidence",
			// Common (from V4)
			"language", "schema_version",
		},
	}
}

// ActionItemsSchema returns the JSON schema for action item extraction
func ActionItemsSchema() *genai.Schema {
	actionItemSchema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"task": {
				Type:        genai.TypeString,
				Description: "The action item task description",
			},
			"assignee": {
				Type:        genai.TypeString,
				Description: "Name of the person assigned to this task, or empty if unassigned",
			},
			"priority": {
				Type:        genai.TypeString,
				Description: "Priority level: 'low' (nice-to-haves, non-urgent), 'medium' (standard follow-ups, default), 'high' (urgent, blocking, explicit deadlines). Default to 'medium' if unclear.",
				Enum:        []string{"low", "medium", "high"},
			},
			"due_date": {
				Type:        genai.TypeString,
				Description: "Relative due date as a duration string like '3 days', '1 week', '2 weeks', '1 month'. Infer from mentioned deadlines or task complexity. Most tasks fall in the 1-2 week range. Leave empty if no reasonable timeframe.",
			},
		},
		Required: []string{"task"},
	}

	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"internal": {
				Type:        genai.TypeArray,
				Description: "Action items for our internal team (Sales, CSM, Support, Engineering)",
				Items:       actionItemSchema,
			},
			"external": {
				Type:        genai.TypeArray,
				Description: "Action items for the customer or external parties",
				Items:       actionItemSchema,
			},
		},
		Required: []string{"internal", "external"},
	}
}

// RetryableGeminiClient wraps GeminiClient with retry logic
type RetryableGeminiClient struct {
	client      *GeminiClient
	maxRetries  int
	initialWait time.Duration
}

// NewRetryableGeminiClient creates a client with retry logic
// The model parameter defaults to GeminiModel (flash) if empty.
func NewRetryableGeminiClient(ctx context.Context, projectID string, model string) (*RetryableGeminiClient, error) {
	client, err := NewGeminiClient(ctx, projectID, model)
	if err != nil {
		return nil, err
	}

	return &RetryableGeminiClient{
		client:      client,
		maxRetries:  3,
		initialWait: 500 * time.Millisecond,
	}, nil
}

// Chat sends a message with automatic retries
func (r *RetryableGeminiClient) Chat(ctx context.Context, systemPrompt string, messages []ChatMessage) (*ChatResult, error) {
	var lastErr error
	wait := r.initialWait

	for attempt := 0; attempt < r.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}

		result, err := r.client.Chat(ctx, systemPrompt, messages)
		if err == nil {
			return result, nil
		}

		lastErr = err

		if !isRetryableGeminiError(err) {
			return nil, err
		}
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// ChatWithTools sends a message with tools and automatic retries
func (r *RetryableGeminiClient) ChatWithTools(ctx context.Context, req GeminiChatWithToolsRequest) (*ChatResult, []GeminiFunctionCall, []*genai.Content, error) {
	var lastErr error
	wait := r.initialWait

	for attempt := 0; attempt < r.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, nil, nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}

		result, functionCalls, content, err := r.client.ChatWithTools(ctx, req)
		if err == nil {
			return result, functionCalls, content, nil
		}

		lastErr = err

		if !isRetryableGeminiError(err) {
			return nil, nil, nil, err
		}
	}

	return nil, nil, nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// ChatWithSchema sends a message with response schema and automatic retries
func (r *RetryableGeminiClient) ChatWithSchema(ctx context.Context, systemPrompt string, messages []ChatMessage, responseSchema *genai.Schema, opts ...ChatWithSchemaOptions) (*ChatResult, error) {
	var lastErr error
	wait := r.initialWait

	for attempt := 0; attempt < r.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}

		result, err := r.client.ChatWithSchema(ctx, systemPrompt, messages, responseSchema, opts...)
		if err == nil {
			return result, nil
		}

		lastErr = err

		if !isRetryableGeminiError(err) {
			return nil, err
		}
	}

	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// isRetryableGeminiError checks if an error should trigger a retry
func isRetryableGeminiError(err error) bool {
	errStr := strings.ToLower(err.Error())
	retryablePatterns := []string{
		"429", "500", "502", "503", "504",
		"rate limit", "quota", "throttl",
		"connection", "timeout", "unavailable",
	}
	for _, pattern := range retryablePatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}
	return false
}
