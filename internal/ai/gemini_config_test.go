package ai

import (
	"testing"

	"google.golang.org/genai"
)

func TestBuildChatWithSchemaConfig_Defaults(t *testing.T) {
	schema := &genai.Schema{Type: genai.TypeObject}
	config := buildChatWithSchemaConfig(schema)

	if config.MaxOutputTokens != 8192 {
		t.Errorf("Expected MaxOutputTokens to be 8192, got %d", config.MaxOutputTokens)
	}

	if config.ResponseMIMEType != "application/json" {
		t.Errorf("Expected ResponseMIMEType to be application/json, got %s", config.ResponseMIMEType)
	}
}

func TestGeminiProModelUsesStableFlash(t *testing.T) {
	if GeminiProModel != "gemini-3.5-flash" {
		t.Fatalf("GeminiProModel = %q, want %q", GeminiProModel, "gemini-3.5-flash")
	}
}

func TestBuildGeminiTextConfig_ConstrainsGemini3ThinkingForChat(t *testing.T) {
	config := buildGeminiTextConfig(GeminiProModel, 4096)

	if config.ThinkingConfig == nil {
		t.Fatal("Expected ThinkingConfig to be set for Gemini 3 chat")
	}
	if config.ThinkingConfig.ThinkingLevel != genai.ThinkingLevelLow {
		t.Fatalf("ThinkingLevel = %q, want %q", config.ThinkingConfig.ThinkingLevel, genai.ThinkingLevelLow)
	}
}

func TestBuildGeminiTextConfig_DoesNotUseThinkingLevelForGemini25(t *testing.T) {
	config := buildGeminiTextConfig("gemini-2.5-flash", 4096)

	if config.ThinkingConfig != nil {
		t.Fatalf("ThinkingConfig = %#v, want nil for Gemini 2.5 text config", config.ThinkingConfig)
	}
}

func TestBuildChatWithSchemaConfig_WithOption(t *testing.T) {
	schema := &genai.Schema{Type: genai.TypeObject}
	config := buildChatWithSchemaConfig(schema, ChatWithSchemaOptions{MaxOutputTokens: 1024})

	if config.MaxOutputTokens != 1024 {
		t.Errorf("Expected MaxOutputTokens to be 1024, got %d", config.MaxOutputTokens)
	}
}
