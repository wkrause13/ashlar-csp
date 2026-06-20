// Package mcp provides the MCP (Model Context Protocol) server implementation
// for exposing portfolio analysis tools to the kagent insights agent.
//
// The package includes:
//   - server.go: MCP server setup and configuration
//   - db.go: Database connection helper for tool handlers
//   - embedding.go: Embedding service client wrapper for semantic search
//   - tools/: Individual tool handler implementations
package mcp
