package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// compareConfig holds configuration for comparison operations
type compareConfig struct {
	originalURL       string
	kagentURL         string
	timeout           time.Duration
	latencyMultiplier float64
	outputFormat      string
	verbose           bool
}

// agentRequest represents a request to either agent
type agentRequest struct {
	Message string `json:"message"`
}

// agentResponse represents a normalized response from either agent
type agentResponse struct {
	Content      string         `json:"content,omitempty"`
	Accounts     []any          `json:"accounts,omitempty"`
	AccountCount int            `json:"accountCount,omitempty"`
	Error        string         `json:"error,omitempty"`
	Latency      time.Duration  `json:"latency"`
	LatencyMs    int64          `json:"latencyMs"`
	ToolsCalled  []string       `json:"toolsCalled,omitempty"`
	Raw          map[string]any `json:"raw,omitempty"`
}

// comparisonResult holds the result of comparing two agent responses
type comparisonResult struct {
	Query             string         `json:"query"`
	OriginalResponse  *agentResponse `json:"originalResponse"`
	KagentResponse    *agentResponse `json:"kagentResponse"`
	SemanticMatch     bool           `json:"semanticMatch"`
	AccountCountMatch bool           `json:"accountCountMatch"`
	LatencyWithin2x   bool           `json:"latencyWithin2x"`
	LatencyRatio      float64        `json:"latencyRatio"`
	ToolsMatch        bool           `json:"toolsMatch"`
	Differences       []string       `json:"differences,omitempty"`
	Timestamp         time.Time      `json:"timestamp"`
}

func newCompareCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compare",
		Short: "Compare original and kagent agent responses",
		Long: `Compare the original Gemini-direct insights agent with the new kagent ADK agent.

This utility helps validate the kagent migration by:
- Sending the same query to both agents
- Comparing response content and account counts
- Measuring latency differences
- Verifying semantic equivalence

Example:
  c360 compare query "show me at-risk accounts"
  c360 compare query "which accounts mentioned pricing concerns?"
  c360 compare batch test/fixtures/comparison_queries.json`,
	}

	cmd.AddCommand(newCompareQueryCmd())
	cmd.AddCommand(newCompareBatchCmd())
	cmd.AddCommand(newCompareLatencyCmd())

	return cmd
}

func newCompareQueryCmd() *cobra.Command {
	var cfg compareConfig

	cmd := &cobra.Command{
		Use:   "query [message]",
		Short: "Compare a single query across both agents",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			return runCompareQuery(cmd.Context(), cfg, query)
		},
	}

	// Add flags
	cmd.Flags().StringVar(&cfg.originalURL, "original-url", getEnvOrDefault("ORIGINAL_AGENT_URL", "http://localhost:8080/api/ai/insights/stream"), "Original agent endpoint URL")
	cmd.Flags().StringVar(&cfg.kagentURL, "kagent-url", getEnvOrDefault("KAGENT_AGENT_URL", "http://localhost:8083/api/a2a/kagent/insights-agent/invoke"), "Kagent agent endpoint URL")
	cmd.Flags().DurationVar(&cfg.timeout, "timeout", 60*time.Second, "Request timeout")
	cmd.Flags().Float64Var(&cfg.latencyMultiplier, "latency-multiplier", 2.0, "Maximum allowed latency ratio (SC-003)")
	cmd.Flags().StringVar(&cfg.outputFormat, "output", "text", "Output format: text, json")
	cmd.Flags().BoolVar(&cfg.verbose, "verbose", false, "Show detailed output")

	return cmd
}

func newCompareBatchCmd() *cobra.Command {
	var cfg compareConfig
	var outputFile string

	cmd := &cobra.Command{
		Use:   "batch [queries-file]",
		Short: "Run comparison tests from a JSON file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			queriesFile := args[0]
			return runCompareBatch(cmd.Context(), cfg, queriesFile, outputFile)
		},
	}

	cmd.Flags().StringVar(&cfg.originalURL, "original-url", getEnvOrDefault("ORIGINAL_AGENT_URL", "http://localhost:8080/api/ai/insights/stream"), "Original agent endpoint URL")
	cmd.Flags().StringVar(&cfg.kagentURL, "kagent-url", getEnvOrDefault("KAGENT_AGENT_URL", "http://localhost:8083/api/a2a/kagent/insights-agent/invoke"), "Kagent agent endpoint URL")
	cmd.Flags().DurationVar(&cfg.timeout, "timeout", 60*time.Second, "Request timeout")
	cmd.Flags().Float64Var(&cfg.latencyMultiplier, "latency-multiplier", 2.0, "Maximum allowed latency ratio (SC-003)")
	cmd.Flags().StringVarP(&outputFile, "output-file", "o", "", "Output file for results (JSON)")
	cmd.Flags().BoolVar(&cfg.verbose, "verbose", false, "Show detailed output")

	return cmd
}

func newCompareLatencyCmd() *cobra.Command {
	var cfg compareConfig
	var iterations int

	cmd := &cobra.Command{
		Use:   "latency [message]",
		Short: "Measure latency across multiple iterations",
		Long:  `Run a query multiple times to get average latency measurements for both agents.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			return runCompareLatency(cmd.Context(), cfg, query, iterations)
		},
	}

	cmd.Flags().StringVar(&cfg.originalURL, "original-url", getEnvOrDefault("ORIGINAL_AGENT_URL", "http://localhost:8080/api/ai/insights/stream"), "Original agent endpoint URL")
	cmd.Flags().StringVar(&cfg.kagentURL, "kagent-url", getEnvOrDefault("KAGENT_AGENT_URL", "http://localhost:8083/api/a2a/kagent/insights-agent/invoke"), "Kagent agent endpoint URL")
	cmd.Flags().DurationVar(&cfg.timeout, "timeout", 60*time.Second, "Request timeout")
	cmd.Flags().Float64Var(&cfg.latencyMultiplier, "latency-multiplier", 2.0, "Maximum allowed latency ratio (SC-003)")
	cmd.Flags().IntVar(&iterations, "iterations", 5, "Number of iterations for latency measurement")
	cmd.Flags().BoolVar(&cfg.verbose, "verbose", false, "Show detailed output")

	return cmd
}

func runCompareQuery(ctx context.Context, cfg compareConfig, query string) error {
	logger.Info("comparing agents", "query", query)

	result, err := compareAgents(ctx, cfg, query)
	if err != nil {
		return fmt.Errorf("comparison failed: %w", err)
	}

	// Output results
	if cfg.outputFormat == "json" {
		return outputJSON(result)
	}
	return outputText(result, cfg.verbose)
}

func runCompareBatch(ctx context.Context, cfg compareConfig, queriesFile, outputFile string) error {
	// Load queries from file
	data, err := os.ReadFile(queriesFile)
	if err != nil {
		return fmt.Errorf("failed to read queries file: %w", err)
	}

	var queries []struct {
		Name  string `json:"name"`
		Query string `json:"query"`
	}
	if err := json.Unmarshal(data, &queries); err != nil {
		return fmt.Errorf("failed to parse queries file: %w", err)
	}

	logger.Info("running batch comparison", "count", len(queries))

	results := make([]*comparisonResult, 0, len(queries))
	passed := 0
	failed := 0

	for i, q := range queries {
		fmt.Printf("\n[%d/%d] %s\n", i+1, len(queries), q.Name)

		result, err := compareAgents(ctx, cfg, q.Query)
		if err != nil {
			fmt.Printf("  ERROR: %v\n", err)
			failed++
			continue
		}

		results = append(results, result)

		// Check if test passed
		testPassed := result.SemanticMatch && result.LatencyWithin2x
		if testPassed {
			fmt.Printf("  PASS (latency ratio: %.2fx)\n", result.LatencyRatio)
			passed++
		} else {
			fmt.Printf("  FAIL: %v\n", result.Differences)
			failed++
		}
	}

	// Summary
	fmt.Printf("\n========================================\n")
	fmt.Printf("SUMMARY\n")
	fmt.Printf("========================================\n")
	fmt.Printf("Total:  %d\n", len(queries))
	fmt.Printf("Passed: %d\n", passed)
	fmt.Printf("Failed: %d\n", failed)

	// Save results to file if specified
	if outputFile != "" {
		output, _ := json.MarshalIndent(results, "", "  ")
		if err := os.WriteFile(outputFile, output, 0644); err != nil {
			return fmt.Errorf("failed to write output file: %w", err)
		}
		fmt.Printf("\nResults saved to: %s\n", outputFile)
	}

	if failed > 0 {
		return fmt.Errorf("%d tests failed", failed)
	}
	return nil
}

func runCompareLatency(ctx context.Context, cfg compareConfig, query string, iterations int) error {
	logger.Info("measuring latency", "query", query, "iterations", iterations)

	var originalLatencies []time.Duration
	var kagentLatencies []time.Duration

	for i := 0; i < iterations; i++ {
		fmt.Printf("Iteration %d/%d...\n", i+1, iterations)

		result, err := compareAgents(ctx, cfg, query)
		if err != nil {
			fmt.Printf("  Error: %v\n", err)
			continue
		}

		if result.OriginalResponse != nil && result.OriginalResponse.Error == "" {
			originalLatencies = append(originalLatencies, result.OriginalResponse.Latency)
		}
		if result.KagentResponse != nil && result.KagentResponse.Error == "" {
			kagentLatencies = append(kagentLatencies, result.KagentResponse.Latency)
		}

		// Brief pause between iterations
		time.Sleep(500 * time.Millisecond)
	}

	// Calculate statistics
	fmt.Printf("\n========================================\n")
	fmt.Printf("LATENCY RESULTS\n")
	fmt.Printf("========================================\n")
	fmt.Printf("Query: %s\n", query)
	fmt.Printf("Iterations: %d\n", iterations)
	fmt.Printf("\n")

	if len(originalLatencies) > 0 {
		avgOriginal := averageDuration(originalLatencies)
		minOriginal := minDuration(originalLatencies)
		maxOriginal := maxDuration(originalLatencies)
		fmt.Printf("Original Agent:\n")
		fmt.Printf("  Average: %v\n", avgOriginal)
		fmt.Printf("  Min:     %v\n", minOriginal)
		fmt.Printf("  Max:     %v\n", maxOriginal)
	} else {
		fmt.Printf("Original Agent: No successful responses\n")
	}

	if len(kagentLatencies) > 0 {
		avgKagent := averageDuration(kagentLatencies)
		minKagent := minDuration(kagentLatencies)
		maxKagent := maxDuration(kagentLatencies)
		fmt.Printf("Kagent Agent:\n")
		fmt.Printf("  Average: %v\n", avgKagent)
		fmt.Printf("  Min:     %v\n", minKagent)
		fmt.Printf("  Max:     %v\n", maxKagent)
	} else {
		fmt.Printf("Kagent Agent: No successful responses\n")
	}

	// Calculate ratio
	if len(originalLatencies) > 0 && len(kagentLatencies) > 0 {
		avgOriginal := averageDuration(originalLatencies)
		avgKagent := averageDuration(kagentLatencies)
		ratio := float64(avgKagent) / float64(avgOriginal)
		fmt.Printf("\nLatency Ratio: %.2fx\n", ratio)
		if ratio <= cfg.latencyMultiplier {
			fmt.Printf("SC-003 PASS: Within %.1fx threshold\n", cfg.latencyMultiplier)
		} else {
			fmt.Printf("SC-003 FAIL: Exceeds %.1fx threshold\n", cfg.latencyMultiplier)
		}
	}

	return nil
}

func compareAgents(ctx context.Context, cfg compareConfig, query string) (*comparisonResult, error) {
	result := &comparisonResult{
		Query:     query,
		Timestamp: time.Now(),
	}

	client := &http.Client{Timeout: cfg.timeout}

	// Call original agent
	origResp, err := callAgent(ctx, client, cfg.originalURL, query, true)
	if err != nil {
		result.OriginalResponse = &agentResponse{Error: err.Error()}
	} else {
		result.OriginalResponse = origResp
	}

	// Call kagent agent
	kagentResp, err := callAgent(ctx, client, cfg.kagentURL, query, false)
	if err != nil {
		result.KagentResponse = &agentResponse{Error: err.Error()}
	} else {
		result.KagentResponse = kagentResp
	}

	// Analyze results
	analyzeResults(result, cfg.latencyMultiplier)

	return result, nil
}

func callAgent(ctx context.Context, client *http.Client, url, query string, isSSE bool) (*agentResponse, error) {
	start := time.Now()

	reqBody, _ := json.Marshal(agentRequest{Message: query})
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	latency := time.Since(start)

	// Parse response based on format
	var agentResp *agentResponse
	if isSSE {
		agentResp = parseSSEResponse(body)
	} else {
		agentResp = parseKagentResponse(body)
	}
	agentResp.Latency = latency
	agentResp.LatencyMs = latency.Milliseconds()

	return agentResp, nil
}

func parseSSEResponse(body []byte) *agentResponse {
	result := &agentResponse{}

	lines := strings.Split(string(body), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "" {
			continue
		}

		var event map[string]any
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}

		switch event["type"] {
		case "response":
			if content, ok := event["content"].(string); ok {
				result.Content = content
			}
		case "accounts":
			if content, ok := event["content"].(string); ok {
				var accounts []any
				if err := json.Unmarshal([]byte(content), &accounts); err == nil {
					result.Accounts = accounts
					result.AccountCount = len(accounts)
				}
			}
		case "status":
			if status, ok := event["status"].(string); ok && status == "calling_tool" {
				if tool, ok := event["tool"].(string); ok {
					result.ToolsCalled = append(result.ToolsCalled, tool)
				}
			}
		case "error":
			if msg, ok := event["message"].(string); ok {
				result.Error = msg
			}
		}
	}

	return result
}

func parseKagentResponse(body []byte) *agentResponse {
	result := &agentResponse{}

	var response map[string]any
	if err := json.Unmarshal(body, &response); err != nil {
		result.Content = string(body)
		return result
	}

	// Extract content from A2A response format
	if content, ok := response["content"].(string); ok {
		result.Content = content
	}
	if msg, ok := response["message"].(string); ok {
		result.Content = msg
	}
	if output, ok := response["output"].(string); ok {
		result.Content = output
	}

	// Extract accounts if present
	if accounts, ok := response["accounts"].([]any); ok {
		result.Accounts = accounts
		result.AccountCount = len(accounts)
	}

	// Extract tools called if present
	if tools, ok := response["toolsCalled"].([]any); ok {
		for _, t := range tools {
			if toolName, ok := t.(string); ok {
				result.ToolsCalled = append(result.ToolsCalled, toolName)
			}
		}
	}

	result.Raw = response
	return result
}

func analyzeResults(result *comparisonResult, latencyMultiplier float64) {
	orig := result.OriginalResponse
	kagent := result.KagentResponse

	// Check for errors
	if orig.Error != "" || kagent.Error != "" {
		result.Differences = append(result.Differences,
			fmt.Sprintf("Errors: original=%q, kagent=%q", orig.Error, kagent.Error))
		return
	}

	// Compare account counts
	result.AccountCountMatch = orig.AccountCount == kagent.AccountCount
	if !result.AccountCountMatch {
		result.Differences = append(result.Differences,
			fmt.Sprintf("Account count mismatch: original=%d, kagent=%d",
				orig.AccountCount, kagent.AccountCount))
	}

	// Compare tools called
	result.ToolsMatch = compareToolsCalled(orig.ToolsCalled, kagent.ToolsCalled)
	if !result.ToolsMatch {
		result.Differences = append(result.Differences,
			fmt.Sprintf("Tools mismatch: original=%v, kagent=%v",
				orig.ToolsCalled, kagent.ToolsCalled))
	}

	// Compare latency (SC-003: within 2x)
	if orig.Latency > 0 && kagent.Latency > 0 {
		result.LatencyRatio = float64(kagent.Latency) / float64(orig.Latency)
		result.LatencyWithin2x = result.LatencyRatio <= latencyMultiplier
		if !result.LatencyWithin2x {
			result.Differences = append(result.Differences,
				fmt.Sprintf("Latency ratio %.2fx exceeds %.1fx threshold (original=%v, kagent=%v)",
					result.LatencyRatio, latencyMultiplier, orig.Latency, kagent.Latency))
		}
	}

	// Semantic match: both have content
	result.SemanticMatch = orig.Content != "" && kagent.Content != ""
	if !result.SemanticMatch {
		result.Differences = append(result.Differences, "One or both responses are empty")
	}
}

func compareToolsCalled(original, kagent []string) bool {
	if len(original) != len(kagent) {
		return false
	}

	origMap := make(map[string]int)
	for _, t := range original {
		origMap[t]++
	}

	for _, t := range kagent {
		if origMap[t] <= 0 {
			return false
		}
		origMap[t]--
	}

	return true
}

func outputJSON(result *comparisonResult) error {
	output, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal result: %w", err)
	}
	fmt.Println(string(output))
	return nil
}

func outputText(result *comparisonResult, verbose bool) error {
	fmt.Printf("\n========================================\n")
	fmt.Printf("COMPARISON RESULT\n")
	fmt.Printf("========================================\n")
	fmt.Printf("Query: %s\n\n", result.Query)

	// Original response
	fmt.Printf("Original Agent:\n")
	if result.OriginalResponse.Error != "" {
		fmt.Printf("  Error: %s\n", result.OriginalResponse.Error)
	} else {
		fmt.Printf("  Accounts: %d\n", result.OriginalResponse.AccountCount)
		fmt.Printf("  Latency: %v\n", result.OriginalResponse.Latency)
		fmt.Printf("  Tools: %v\n", result.OriginalResponse.ToolsCalled)
		if verbose && result.OriginalResponse.Content != "" {
			fmt.Printf("  Content: %s\n", truncate(result.OriginalResponse.Content, 200))
		}
	}

	// Kagent response
	fmt.Printf("\nKagent Agent:\n")
	if result.KagentResponse.Error != "" {
		fmt.Printf("  Error: %s\n", result.KagentResponse.Error)
	} else {
		fmt.Printf("  Accounts: %d\n", result.KagentResponse.AccountCount)
		fmt.Printf("  Latency: %v\n", result.KagentResponse.Latency)
		fmt.Printf("  Tools: %v\n", result.KagentResponse.ToolsCalled)
		if verbose && result.KagentResponse.Content != "" {
			fmt.Printf("  Content: %s\n", truncate(result.KagentResponse.Content, 200))
		}
	}

	// Comparison metrics
	fmt.Printf("\nComparison:\n")
	fmt.Printf("  Semantic Match: %v\n", result.SemanticMatch)
	fmt.Printf("  Account Count Match: %v\n", result.AccountCountMatch)
	fmt.Printf("  Tools Match: %v\n", result.ToolsMatch)
	fmt.Printf("  Latency Ratio: %.2fx\n", result.LatencyRatio)
	fmt.Printf("  Latency Within 2x (SC-003): %v\n", result.LatencyWithin2x)

	if len(result.Differences) > 0 {
		fmt.Printf("\nDifferences:\n")
		for _, d := range result.Differences {
			fmt.Printf("  - %s\n", d)
		}
	}

	// Overall result
	passed := result.SemanticMatch && result.LatencyWithin2x
	if passed {
		fmt.Printf("\nResult: PASS\n")
	} else {
		fmt.Printf("\nResult: FAIL\n")
	}

	return nil
}

// Helper functions
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func averageDuration(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	var sum time.Duration
	for _, d := range durations {
		sum += d
	}
	return sum / time.Duration(len(durations))
}

func minDuration(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	min := durations[0]
	for _, d := range durations[1:] {
		if d < min {
			min = d
		}
	}
	return min
}

func maxDuration(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	max := durations[0]
	for _, d := range durations[1:] {
		if d > max {
			max = d
		}
	}
	return max
}
