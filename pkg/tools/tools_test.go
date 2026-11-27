// Copyright IBM Corp. 2025, 2026
// SPDX-License-Identifier: BUSL-1.1

package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

func TestRegisterTools(t *testing.T) {
	t.Setenv("CONSUL_MCP_ENABLE_WRITE", "")
	// Create a mock MCP server
	mcpServer := &mockMCPServer{
		tools: make(map[string]server.ServerTool),
	}

	// Test tool registration
	RegisterTools(mcpServer, log.New())

	// Verify that tools were registered
	assert.Greater(t, len(mcpServer.tools), 0, "Expected tools to be registered")

	// Check for some expected tools
	expectedTools := []string{
		"catalog_services",
		"catalog_nodes",
		"health_service",
		"kv_get",
		"acl_tokens",
	}

	for _, toolName := range expectedTools {
		_, exists := mcpServer.tools[toolName]
		assert.True(t, exists, "Expected tool %s to be registered", toolName)
	}

	// Check the number of tools registered (write tools are disabled by default)
	assert.Equal(t, 84, len(mcpServer.tools))
}

// Mock MCP Server for testing
type mockMCPServer struct {
	tools map[string]server.ServerTool
}

func (m *mockMCPServer) AddTool(tool mcp.Tool, handler server.ToolHandlerFunc) {
	m.tools[tool.Name] = server.ServerTool{
		Tool:    tool,
		Handler: handler,
	}
}

func TestRegisterToolsWriteDisabledByDefault(t *testing.T) {
	t.Setenv("CONSUL_MCP_ENABLE_WRITE", "")
	mcpServer := &mockMCPServer{tools: make(map[string]server.ServerTool)}
	RegisterTools(mcpServer, log.New())

	for _, name := range []string{"kv_put", "kv_delete", "agent_reload"} {
		_, exists := mcpServer.tools[name]
		assert.False(t, exists, "write tool %s must not be registered by default", name)
	}
	for name, tool := range mcpServer.tools {
		if tool.Tool.Annotations.ReadOnlyHint != nil {
			assert.True(t, *tool.Tool.Annotations.ReadOnlyHint, "tool %s is not read-only but registered without CONSUL_MCP_ENABLE_WRITE", name)
		}
	}
}

func TestRegisterToolsWriteEnabled(t *testing.T) {
	t.Setenv("CONSUL_MCP_ENABLE_WRITE", "true")
	mcpServer := &mockMCPServer{tools: make(map[string]server.ServerTool)}
	RegisterTools(mcpServer, log.New())

	for _, name := range []string{"kv_put", "kv_delete", "agent_reload"} {
		_, exists := mcpServer.tools[name]
		assert.True(t, exists, "write tool %s must be registered when CONSUL_MCP_ENABLE_WRITE=true", name)
	}
}
