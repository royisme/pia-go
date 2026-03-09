package sse

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// Event represents a parsed SSE event
type Event struct {
	Event string
	Data  string
}

// Parser parses SSE streams
type Parser struct {
	events  chan Event
	scanner *bufio.Scanner
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewParser creates a new SSE parser
func NewParser() *Parser {
	return &Parser{
		events: make(chan Event, 10),
		done:   make(chan struct{}),
	}
}

// Events returns the channel of parsed events
func (p *Parser) Events() <-chan Event {
	return p.events
}

// Parse starts parsing an SSE stream from the given reader
func (p *Parser) Parse(ctx context.Context, reader io.Reader) {
	p.scanner = bufio.NewScanner(reader)
	p.ctx, p.cancel = context.WithCancel(ctx)

	go func() {
		defer close(p.events)
		defer close(p.done)

		for p.scanner.Scan() {
			select {
			case <-p.ctx.Done():
				return
			default:
			}

			line := p.scanner.Text()
			if line == "" {
				continue
			}

			// Parse SSE format: "event: type" or "data: json"
			var eventType, data string
			if len(line) > 6 && line[:6] == "event:" {
				eventType = line[6:]
				// Wait for data line
				if !p.scanner.Scan() {
					break
				}
				line = p.scanner.Text()
				if len(line) > 5 && line[:5] == "data:" {
					data = line[5:]
				}
			} else if len(line) > 5 && line[:5] == "data:" {
				data = line[5:]
			}

			if data != "" {
				select {
				case p.events <- Event{Event: eventType, Data: data}:
				case <-p.ctx.Done():
					return
				}
			}
		}
	}()
}

// Close closes the parser
func (p *Parser) Close() {
	if p.cancel != nil {
		p.cancel()
	}
	if p.done != nil {
		<-p.done
	}
}

// ---------------------------------------------------------------------------
// HTTP SSE Client
// ---------------------------------------------------------------------------

// Client provides SSE streaming over HTTP
type Client struct {
	Client *http.Client
}

// NewClient creates a new SSE client
func NewClient() *Client {
	return &Client{
		Client: &http.Client{},
	}
}

// Stream sends a request and streams SSE events
func (c *Client) Stream(ctx context.Context, url string, body []byte, headers map[string]string) (<-chan Event, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	if body != nil {
		req.Body = io.NopCloser(bytesBuffer(body))
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close() //nolint:errcheck
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, respBody)
	}

	parser := NewParser()
	parser.Parse(ctx, resp.Body)

	return parser.Events(), nil
}

type bytesReader struct {
	data []byte
	pos  int
}

func bytesBuffer(data []byte) io.Reader {
	return &bytesReader{data: data}
}

func (r *bytesReader) Read(p []byte) (n int, err error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n = copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

// ParseEvent parses an SSE event data as JSON
func ParseEvent(data string, v interface{}) error {
	return json.Unmarshal([]byte(data), v)
}
