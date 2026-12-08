// Package mcp provides types and utilities for Model Context Protocol (MCP) client integration.
//
// MCP allows go-magnetar to connect to external tool servers that expose capabilities
// via the Model Context Protocol. Servers can be launched as local subprocesses (stdio)
// or connected over HTTP.
//
// Configuration is loaded from individual YAML files in the mcp/ subdirectory of the
// config directory (e.g., ~/.go-magnetar/mcp/*.yml). Each file describes a single MCP
// server with its connection type, command or URL, and optional environment variables.
package mcp
