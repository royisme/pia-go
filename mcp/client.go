package mcp

import (
	"encoding/json"
	"fmt"
	"sync"
)

// ---------------------------------------------------------------------------
// MCP Client
// ---------------------------------------------------------------------------

// Client represents an MCP client that manages the connection lifecycle.
type Client struct {
	transport    Transport
	serverInfo   *ServerInfo
	capabilities *ServerCapabilities
	mu           sync.Mutex
}

// NewClient creates a new MCP client from a transport.
func NewClient(transport Transport) *Client {
	return &Client{
		transport: transport,
	}
}

// ConnectStdio connects to an MCP server via stdio.
func ConnectStdio(command string, args []string, env map[string]string) (*Client, error) {
	transport, err := NewStdioTransport(command, args, env)
	if err != nil {
		return nil, err
	}

	client := NewClient(transport)
	if err := client.Initialize(); err != nil {
		_ = transport.Close() // best effort
		return nil, err
	}

	return client, nil
}

// ConnectHTTP connects to an MCP server via HTTP.
func ConnectHTTP(url string) (*Client, error) {
	transport := NewHttpTransport(url)

	client := NewClient(transport)
	if err := client.Initialize(); err != nil {
		_ = transport.Close() // best effort
		return nil, err
	}

	return client, nil
}

// Initialize performs the MCP handshake.
func (c *Client) Initialize() error {
	params := map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"capabilities":    struct{}{},
		"clientInfo":      DefaultClientInfo(),
	}

	req := NewJSONRPCRequest("initialize", params)
	resp, err := c.transport.Send(req)
	if err != nil {
		return err
	}

	if resp.Error != nil {
		return &McpError{
			Code:    resp.Error.Code,
			Message: resp.Error.Message,
		}
	}

	if resp.Result == nil {
		return NewMcpError(ErrCodeProtocol, "Response has neither result nor error")
	}

	var result InitializeResult
	if err := json.Unmarshal(*resp.Result, &result); err != nil {
		return NewMcpError(ErrCodeProtocol, fmt.Sprintf("parse initialize result: %v", err))
	}

	c.serverInfo = &result.ServerInfo
	c.capabilities = &result.Capabilities

	// Send initialized notification (no response expected)
	notifyReq := NewJSONRPCRequest("notifications/initialized", nil)
	_, _ = c.transport.Send(notifyReq) // Best-effort; ignore errors

	return nil
}

// ServerInfo returns the server information.
func (c *Client) ServerInfo() *ServerInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serverInfo
}

// Capabilities returns the server capabilities.
func (c *Client) Capabilities() *ServerCapabilities {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.capabilities
}

// ListTools lists available tools from the server.
func (c *Client) ListTools() ([]McpToolInfo, error) {
	req := NewJSONRPCRequest("tools/list", nil)
	resp, err := c.transport.Send(req)
	if err != nil {
		return nil, err
	}

	if resp.Error != nil {
		return nil, &McpError{
			Code:    resp.Error.Code,
			Message: resp.Error.Message,
		}
	}

	if resp.Result == nil {
		return nil, NewMcpError(ErrCodeProtocol, "Response has neither result nor error")
	}

	var result ToolsListResult
	if err := json.Unmarshal(*resp.Result, &result); err != nil {
		return nil, NewMcpError(ErrCodeProtocol, fmt.Sprintf("parse tools list: %v", err))
	}

	return result.Tools, nil
}

// CallTool calls a tool on the server.
func (c *Client) CallTool(name string, arguments interface{}) (*McpToolCallResult, error) {
	params := map[string]interface{}{
		"name":      name,
		"arguments": arguments,
	}

	req := NewJSONRPCRequest("tools/call", params)
	resp, err := c.transport.Send(req)
	if err != nil {
		return nil, err
	}

	if resp.Error != nil {
		return nil, &McpError{
			Code:    resp.Error.Code,
			Message: resp.Error.Message,
		}
	}

	if resp.Result == nil {
		return nil, NewMcpError(ErrCodeProtocol, "Response has neither result nor error")
	}

	var result McpToolCallResult
	if err := json.Unmarshal(*resp.Result, &result); err != nil {
		return nil, NewMcpError(ErrCodeProtocol, fmt.Sprintf("parse tool call result: %v", err))
	}

	return &result, nil
}

// Close closes the connection.
func (c *Client) Close() error {
	return c.transport.Close()
}
