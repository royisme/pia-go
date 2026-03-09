package mcp

import (
	"encoding/json"
	"fmt"
	"sync/atomic"
)

// ---------------------------------------------------------------------------
// JSON-RPC 2.0
// ---------------------------------------------------------------------------

// RequestID generates unique IDs for JSON-RPC requests.
var requestIDCounter uint64

func nextRequestID() uint64 {
	return atomic.AddUint64(&requestIDCounter, 1)
}

// JSONRPCRequest represents a JSON-RPC 2.0 request.
type JSONRPCRequest struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      uint64           `json:"id"`
	Method  string           `json:"method"`
	Params  *json.RawMessage `json:"params,omitempty"`
}

// NewJSONRPCRequest creates a new JSON-RPC request.
func NewJSONRPCRequest(method string, params interface{}) *JSONRPCRequest {
	var paramsPtr *json.RawMessage
	if params != nil {
		b, _ := json.Marshal(params)
		raw := json.RawMessage(b)
		paramsPtr = &raw
	}
	return &JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      nextRequestID(),
		Method:  method,
		Params:  paramsPtr,
	}
}

// JSONRPCResponse represents a JSON-RPC 2.0 response.
type JSONRPCResponse struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *uint64          `json:"id,omitempty"`
	Result  *json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError    `json:"error,omitempty"`
}

// JSONRPCError represents a JSON-RPC 2.0 error.
type JSONRPCError struct {
	Code    int64            `json:"code"`
	Message string           `json:"message"`
	Data    *json.RawMessage `json:"data,omitempty"`
}

// Error returns a formatted error string.
func (e *JSONRPCError) Error() string {
	return fmt.Sprintf("JSONRPC error %d: %s", e.Code, e.Message)
}

// ---------------------------------------------------------------------------
// MCP Protocol Types
// ---------------------------------------------------------------------------

// ClientInfo is sent during initialization.
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// DefaultClientInfo returns the default client info.
func DefaultClientInfo() ClientInfo {
	return ClientInfo{
		Name:    "yoagent",
		Version: "0.1.0",
	}
}

// ServerInfo represents server information.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ServerCapabilities represents the server's capabilities.
type ServerCapabilities struct {
	Tools *struct{} `json:"tools,omitempty"`
}

// InitializeParams params for the initialize request.
type InitializeParams struct {
	ProtocolVersion string     `json:"protocolVersion"`
	Capabilities    struct{}   `json:"capabilities"`
	ClientInfo      ClientInfo `json:"clientInfo"`
}

// InitializeResult from the server.
type InitializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    ServerCapabilities `json:"capabilities"`
	ServerInfo      ServerInfo         `json:"serverInfo"`
}

// ToolsListResult from tools/list.
type ToolsListResult struct {
	Tools []McpToolInfo `json:"tools"`
}

// McpToolInfo represents an MCP tool.
type McpToolInfo struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// McpToolCallResult from tools/call.
type McpToolCallResult struct {
	Content []McpContent `json:"content"`
	IsError bool         `json:"isError,omitempty"`
}

// McpContent represents content from an MCP tool.
type McpContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// ---------------------------------------------------------------------------
// MCP Error
// ---------------------------------------------------------------------------

// McpError represents an MCP error.
type McpError struct {
	Code    int64
	Message string
	Err     error
}

// Error returns a formatted error string.
func (e *McpError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("MCP error %d: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("MCP error %d: %s", e.Code, e.Message)
}

// Unwrap returns the underlying error.
func (e *McpError) Unwrap() error {
	return e.Err
}

// NewMcpError creates a new MCP error.
func NewMcpError(code int64, message string) *McpError {
	return &McpError{Code: code, Message: message}
}

// NewMcpErrorf creates a new MCP error with formatting.
func NewMcpErrorf(code int64, format string, args ...interface{}) *McpError {
	return &McpError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Error codes
const (
	ErrCodeParseError     = -32700
	ErrCodeInvalidRequest = -32600
	ErrCodeMethodNotFound = -32601
	ErrCodeInvalidParams  = -32602
	ErrCodeInternalError  = -32603

	ErrCodeTransport = -32000
	ErrCodeProtocol  = -32001
)
