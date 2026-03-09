package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sync"
)

// ---------------------------------------------------------------------------
// Transport Interface
// ---------------------------------------------------------------------------

// Transport is the interface for MCP transports.
type Transport interface {
	// Send sends a JSON-RPC request and returns the response.
	Send(req *JSONRPCRequest) (*JSONRPCResponse, error)
	// Close closes the transport.
	Close() error
}

// ---------------------------------------------------------------------------
// Stdio Transport
// ---------------------------------------------------------------------------

// StdioTransport communicates with an MCP server via stdio.
type StdioTransport struct {
	stdin  io.Writer
	stdout *bufio.Reader
	cmd    *exec.Cmd
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
}

// NewStdioTransport creates a new stdio transport.
func NewStdioTransport(command string, args []string, env map[string]string) (*StdioTransport, error) {
	ctx, cancel := context.WithCancel(context.Background())

	cmd := exec.CommandContext(ctx, command, args...)
	for k, v := range env {
		cmd.Env = append(os.Environ(), k+"="+v)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("stdin pipe: %v", err))
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("stdout pipe: %v", err))
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("start process: %v", err))
	}

	return &StdioTransport{
		stdin:  stdin,
		stdout: bufio.NewReader(stdout),
		cmd:    cmd,
		ctx:    ctx,
		cancel: cancel,
	}, nil
}

// Send sends a JSON-RPC request via stdio.
func (t *StdioTransport) Send(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	data, err := json.Marshal(req)
	if err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("marshal request: %v", err))
	}

	data = append(data, '\n')
	if _, err := t.stdin.Write(data); err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("write request: %v", err))
	}

	// Read response line
	line, err := t.stdout.ReadString('\n')
	if err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("read response: %v", err))
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("unmarshal response: %v", err))
	}

	return &resp, nil
}

// Close closes the stdio transport.
func (t *StdioTransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.cancel != nil {
		t.cancel()
	}
	if t.cmd.Process != nil {
		_ = t.cmd.Process.Kill() // best effort
	}
	_ = t.cmd.Wait() // best effort
	return nil
}

// ---------------------------------------------------------------------------
// HTTP Transport
// ---------------------------------------------------------------------------

// HttpTransport communicates with an MCP server via HTTP.
type HttpTransport struct {
	client  *http.Client
	baseURL string
}

// NewHttpTransport creates a new HTTP transport.
func NewHttpTransport(url string) *HttpTransport {
	// Trim trailing slash
	url = trimTrailingSlash(url)
	return &HttpTransport{
		client:  &http.Client{},
		baseURL: url,
	}
}

func trimTrailingSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

// Send sends a JSON-RPC request via HTTP.
func (t *HttpTransport) Send(req *JSONRPCRequest) (*JSONRPCResponse, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("marshal request: %v", err))
	}

	resp, err := t.client.Post(t.baseURL, "application/json", bytes.NewReader(data))
	if err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("HTTP error: %v", err))
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("HTTP %d from server", resp.StatusCode))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("read response: %v", err))
	}

	var jsonResp JSONRPCResponse
	if err := json.Unmarshal(body, &jsonResp); err != nil {
		return nil, NewMcpError(ErrCodeTransport, fmt.Sprintf("unmarshal response: %v", err))
	}

	return &jsonResp, nil
}

// Close closes the HTTP transport (no-op for HTTP).
func (t *HttpTransport) Close() error {
	return nil
}
