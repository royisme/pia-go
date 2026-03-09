package mcp

import (
	"encoding/json"
	"fmt"

	"github.com/yologdev/yoagent/types"
)

// ---------------------------------------------------------------------------
// Tool Adapter
// ---------------------------------------------------------------------------

// ToolAdapter wraps an MCP tool as an AgentTool.
type ToolAdapter struct {
	client *Client
	tool   McpToolInfo
	prefix string
}

// NewToolAdapter creates a new MCP tool adapter.
func NewToolAdapter(client *Client, tool McpToolInfo) *ToolAdapter {
	return &ToolAdapter{
		client: client,
		tool:   tool,
	}
}

// WithPrefix creates an adapter with a name prefix.
func (a *ToolAdapter) WithPrefix(prefix string) *ToolAdapter {
	a.prefix = prefix
	return a
}

// Name returns the tool name.
func (a *ToolAdapter) Name() string {
	return a.tool.Name
}

// Label returns the tool label (with prefix if set).
func (a *ToolAdapter) Label() string {
	if a.prefix != "" {
		return a.prefix + "__" + a.tool.Name
	}
	return a.tool.Name
}

// Description returns the tool description.
func (a *ToolAdapter) Description() string {
	if a.tool.Description != "" {
		return a.tool.Description
	}
	return "MCP tool (no description)"
}

// ParametersSchema returns the tool's input schema.
func (a *ToolAdapter) ParametersSchema() json.RawMessage {
	if len(a.tool.InputSchema) == 0 {
		return json.RawMessage(`{"type": "object", "properties": {}}`)
	}
	return a.tool.InputSchema
}

// Execute executes the tool with the given parameters.
func (a *ToolAdapter) Execute(params json.RawMessage, _ types.ToolContext) (types.ToolResult, error) {
	var args interface{}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &args); err != nil {
			return types.ToolResult{}, fmt.Errorf("unmarshal params: %w", err)
		}
	}

	result, err := a.client.CallTool(a.tool.Name, args)
	if err != nil {
		return types.ToolResult{}, fmt.Errorf("MCP call failed: %w", err)
	}

	if result.IsError {
		var errorText string
		for _, content := range result.Content {
			if content.Type == "text" {
				errorText += content.Text
			}
		}
		return types.ToolResult{}, fmt.Errorf("tool error: %s", errorText)
	}

	// Convert MCP content to AgentTool content
	contents := make([]types.Content, 0, len(result.Content))
	for _, c := range result.Content {
		if c.Type == "text" {
			contents = append(contents, types.TextContent(c.Text))
		}
		// Add other content types as needed
	}

	return types.ToolResult{Content: contents}, nil
}

// FromClient creates tool adapters from an MCP client.
func FromClient(client *Client) ([]types.AgentTool, error) {
	tools, err := client.ListTools()
	if err != nil {
		return nil, err
	}

	adapters := make([]types.AgentTool, len(tools))
	for i, tool := range tools {
		adapters[i] = NewToolAdapter(client, tool)
	}

	return adapters, nil
}

// FromClientWithPrefix creates tool adapters with a prefix from an MCP client.
func FromClientWithPrefix(client *Client, prefix string) ([]types.AgentTool, error) {
	tools, err := client.ListTools()
	if err != nil {
		return nil, err
	}

	adapters := make([]types.AgentTool, len(tools))
	for i, tool := range tools {
		adapters[i] = NewToolAdapter(client, tool).WithPrefix(prefix)
	}

	return adapters, nil
}
