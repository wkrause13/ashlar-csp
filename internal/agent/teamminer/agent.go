// Package teamminer drives a model-agnostic agent loop that hits a customer360
// MCP server to refresh account_teams records for a single account.
//
// The agent is designed for unsupervised quarterly runs. Each invocation:
//   - Connects to the MCP server (read+write tools).
//   - Issues chat completions against an OpenAI-compatible endpoint
//     (Fireworks-hosted Kimi K2.6 by default).
//   - Loops sample → tool-call → tool-result until the model stops emitting
//     tool_calls, or the per-account turn cap is reached.
package teamminer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/solo-io/customer360/internal/openai"
)

// Config holds run-time settings for one team-mining invocation.
type Config struct {
	Model             string        // e.g. "accounts/fireworks/models/kimi-k2p6"
	MaxTurnsPerAccnt  int           // default 30
	MaxToolCallsTotal int           // safety net across the run; default 200
	Temperature       float64       // default 0.2
	DryRunWrites      bool          // if true, intercept write tools and return synthetic OK
	HTTPTimeout       time.Duration // applied to OAI client; default 120s
}

// Defaults returns a Config with safe defaults applied.
func (c Config) Defaults() Config {
	if c.Model == "" {
		c.Model = "accounts/fireworks/models/kimi-k2p6"
	}
	if c.MaxTurnsPerAccnt == 0 {
		c.MaxTurnsPerAccnt = 30
	}
	if c.MaxToolCallsTotal == 0 {
		c.MaxToolCallsTotal = 200
	}
	if c.Temperature == 0 {
		c.Temperature = 0.2
	}
	if c.HTTPTimeout == 0 {
		c.HTTPTimeout = 120 * time.Second
	}
	return c
}

// AccountInput identifies an account to mine.
type AccountInput struct {
	CompanyID    string
	AccountName  string
	LastReviewed *time.Time // nil if never reviewed
}

// Result summarizes one account's run.
type Result struct {
	CompanyID      string
	AccountName    string
	Turns          int
	ToolCalls      int
	WriteCallsLive int // succeeded against MCP
	WriteCallsDry  int // intercepted in dry-run
	PromptTokens   int
	CompletionToks int
	FinalSummary   string
	HitTurnCap     bool
	Err            error
}

// Agent runs the team-miner workflow against an MCP session.
type Agent struct {
	OAI    *openai.Client
	MCP    *mcp.ClientSession // already connected
	Config Config
	Logger *slog.Logger
	cached []openai.Tool // tool schemas pulled from MCP
}

// NewAgent prepares an Agent. Caller must call Init before Run.
func NewAgent(oai *openai.Client, mcpSession *mcp.ClientSession, cfg Config, logger *slog.Logger) *Agent {
	if logger == nil {
		logger = slog.Default()
	}
	return &Agent{OAI: oai, MCP: mcpSession, Config: cfg.Defaults(), Logger: logger}
}

// Init lists tools from the MCP server and converts them to OpenAI format.
// Only tools relevant to the team-mining workflow are kept.
func (a *Agent) Init(ctx context.Context) error {
	resp, err := a.MCP.ListTools(ctx, nil)
	if err != nil {
		return fmt.Errorf("list mcp tools: %w", err)
	}
	keep := map[string]bool{
		"get_contacts":               true,
		"get_account_teams":          true,
		"get_account_interactions":   true,
		"create_account_team":        true,
		"update_account_team":        true,
		"add_account_team_member":    true,
		"remove_account_team_member": true,
		"archive_account_team":       true,
	}
	for _, t := range resp.Tools {
		if !keep[t.Name] {
			continue
		}
		var params map[string]any
		if t.InputSchema != nil {
			b, _ := json.Marshal(t.InputSchema)
			_ = json.Unmarshal(b, &params)
		}
		a.cached = append(a.cached, openai.Tool{
			Type: "function",
			Function: openai.ToolFunction{
				Name: t.Name, Description: t.Description, Parameters: params,
			},
		})
	}
	a.Logger.Info("teamminer.Agent initialized", "tools", len(a.cached))
	return nil
}

// writeTools enumerates tools that mutate state. In DryRunWrites mode these
// are intercepted and never sent to MCP.
var writeTools = map[string]bool{
	"create_account_team":        true,
	"update_account_team":        true,
	"add_account_team_member":    true,
	"remove_account_team_member": true,
	"archive_account_team":       true,
}

// Run executes the workflow for one account.
func (a *Agent) Run(ctx context.Context, in AccountInput) Result {
	res := Result{CompanyID: in.CompanyID, AccountName: in.AccountName}

	lastReviewed := "never"
	if in.LastReviewed != nil {
		lastReviewed = in.LastReviewed.Format("2006-01-02")
	}

	messages := []openai.Message{
		{Role: "system", Content: SystemPrompt},
		{Role: "user", Content: fmt.Sprintf(AccountContextTemplate, in.AccountName, in.CompanyID, lastReviewed)},
	}

	temp := a.Config.Temperature
	for turn := 1; turn <= a.Config.MaxTurnsPerAccnt; turn++ {
		res.Turns = turn
		resp, err := a.OAI.Chat(ctx, openai.ChatRequest{
			Model:       a.Config.Model,
			Messages:    messages,
			Tools:       a.cached,
			ToolChoice:  "auto",
			Temperature: &temp,
		})
		if err != nil {
			res.Err = fmt.Errorf("turn %d chat: %w", turn, err)
			return res
		}
		res.PromptTokens += resp.Usage.PromptTokens
		res.CompletionToks += resp.Usage.CompletionTokens

		if len(resp.Choices) == 0 {
			res.Err = fmt.Errorf("turn %d: no choices", turn)
			return res
		}
		msg := resp.Choices[0].Message
		messages = append(messages, msg)

		if len(msg.ToolCalls) == 0 {
			// Model is done; capture summary text.
			res.FinalSummary = strings.TrimSpace(msg.Content)
			return res
		}

		// Dispatch tool calls.
		for _, tc := range msg.ToolCalls {
			res.ToolCalls++
			if res.ToolCalls > a.Config.MaxToolCallsTotal {
				res.Err = fmt.Errorf("hit MaxToolCallsTotal=%d", a.Config.MaxToolCallsTotal)
				return res
			}

			var args map[string]any
			if tc.Function.Arguments != "" {
				if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
					messages = append(messages, openai.Message{
						Role: "tool", ToolCallID: tc.ID,
						Content: fmt.Sprintf(`{"error":"invalid JSON arguments: %s"}`, err.Error()),
					})
					continue
				}
			}

			a.Logger.Info("teamminer.tool",
				"company_id", in.CompanyID, "turn", turn, "tool", tc.Function.Name, "args", args)

			var content string
			if a.Config.DryRunWrites && writeTools[tc.Function.Name] {
				res.WriteCallsDry++
				content = fmt.Sprintf(
					`{"dry_run":true,"would_call":%q,"with_args":%s,"synthetic_result":"OK"}`,
					tc.Function.Name, tc.Function.Arguments)
			} else {
				toolResp, terr := a.MCP.CallTool(ctx, &mcp.CallToolParams{
					Name: tc.Function.Name, Arguments: args,
				})
				if writeTools[tc.Function.Name] {
					res.WriteCallsLive++
				}
				switch {
				case terr != nil:
					content = fmt.Sprintf(`{"error":%q}`, terr.Error())
				case toolResp.IsError:
					var b strings.Builder
					for _, c := range toolResp.Content {
						if tc, ok := c.(*mcp.TextContent); ok {
							b.WriteString(tc.Text)
						}
					}
					content = fmt.Sprintf(`{"error":%q}`, b.String())
				default:
					var b strings.Builder
					for _, c := range toolResp.Content {
						if tc, ok := c.(*mcp.TextContent); ok {
							b.WriteString(tc.Text)
						}
					}
					if b.Len() == 0 {
						content = `{"ok":true}`
					} else {
						content = b.String()
					}
				}
			}

			messages = append(messages, openai.Message{
				Role: "tool", ToolCallID: tc.ID, Content: content,
			})
		}
	}

	res.HitTurnCap = true
	return res
}
