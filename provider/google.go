package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yologdev/yoagent/types"
)

// GoogleProvider implements StreamProvider for Google Generative AI (Gemini)
type GoogleProvider struct {
	BaseURL string
	Headers map[string]string
}

func NewGoogleProvider() *GoogleProvider {
	return &GoogleProvider{
		BaseURL: "https://generativelanguage.googleapis.com",
		Headers: make(map[string]string),
	}
}

func (p *GoogleProvider) WithBaseURL(url string) *GoogleProvider {
	p.BaseURL = url
	return p
}

func (p *GoogleProvider) WithHeader(key, value string) *GoogleProvider {
	p.Headers[key] = value
	return p
}

// ---------------------------------------------------------------------------
// Request/Response Types
// ---------------------------------------------------------------------------

type GoogleRequest struct {
	Contents          []GoogleContent         `json:"contents"`
	SystemInstruction *GooglePart             `json:"systemInstruction,omitempty"`
	Tools             []GoogleTool            `json:"tools,omitempty"`
	GenerationConfig  *GoogleGenerationConfig `json:"generationConfig,omitempty"`
}

type GoogleContent struct {
	Role  string       `json:"role"`
	Parts []GooglePart `json:"parts"`
}

type GooglePart struct {
	Text         string              `json:"text,omitempty"`
	FunctionCall *GoogleFunctionCall `json:"functionCall,omitempty"`
}

type GoogleFunctionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type GoogleFunctionDeclaration struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"`
}

type GoogleTool struct {
	Function GoogleFunctionDeclaration `json:"function"`
}

type GoogleGenerationConfig struct {
	Temperature     *float32 `json:"temperature,omitempty"`
	MaxOutputTokens *int     `json:"maxOutputTokens,omitempty"`
	StopSequences   []string `json:"stopSequences,omitempty"`
}

type GoogleResponse struct {
	Candidates    []GoogleCandidate    `json:"candidates"`
	UsageMetadata *GoogleUsageMetadata `json:"usageMetadata,omitempty"`
}

type GoogleCandidate struct {
	Content GoogleContent `json:"content"`
}

type GoogleUsageMetadata struct {
	PromptTokenCount     int `json:"promptTokenCount,omitempty"`
	CandidatesTokenCount int `json:"candidatesTokenCount,omitempty"`
	TotalTokenCount      int `json:"totalTokenCount,omitempty"`
}

// Google streaming chunk
type GoogleChunk struct {
	Candidates []GoogleCandidate `json:"candidates"`
}

type GooglePartChunk struct {
	Text         string                   `json:"text,omitempty"`
	FunctionCall *GoogleFunctionCallChunk `json:"functionCall,omitempty"`
}

type GoogleFunctionCallChunk struct {
	Name string `json:"name,omitempty"`
	Args string `json:"args,omitempty"`
}

// GoogleToolCall represents a tool call from Google
type GoogleToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// ---------------------------------------------------------------------------
// Stream Implementation
// ---------------------------------------------------------------------------

func (p *GoogleProvider) Stream(ctx context.Context, config StreamConfig, events chan<- StreamEvent) error {
	model := config.Model
	if model == "" {
		model = "gemini-2.0-flash"
	}

	// Build URL with API key
	apiKey := config.APIKey
	url := fmt.Sprintf("%s/v1beta/models/%s:streamGenerateContent?alt=sse&key=%s",
		p.BaseURL, model, apiKey)

	// Build request body
	body := buildGoogleRequest(config)

	// Create HTTP request
	client := &http.Client{}
	bodyBytes, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return &ProviderError{Network: err.Error()}
	}

	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range p.Headers {
		httpReq.Header.Set(k, v)
	}

	// Send request
	resp, err := client.Do(httpReq)
	if err != nil {
		return &ProviderError{Network: err.Error()}
	}
	defer resp.Body.Close() //nolint:errcheck

	if !isSuccess(resp.StatusCode) {
		body, _ := io.ReadAll(resp.Body)
		return ClassifyError(resp.StatusCode, string(body))
	}

	// Send start event
	events <- StreamEvent{Type: StreamEventStart}

	// Parse SSE stream
	scanner := bufio.NewScanner(resp.Body)
	var content []types.Content
	var usage types.Usage
	var stopReason types.StopReason

	toolCalls := make(map[int]*GoogleToolCall)
	var currentToolCall *GoogleToolCall

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}

		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}

		var chunk GoogleChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		for _, candidate := range chunk.Candidates {
			for _, part := range candidate.Content.Parts {
				// Text content
				if part.Text != "" {
					events <- StreamEvent{
						Type:         StreamEventTextDelta,
						ContentIndex: len(content),
						Delta:        part.Text,
					}
					content = append(content, types.TextContent(part.Text))
				}

				// Function call
				if part.FunctionCall != nil {
					id := fmt.Sprintf("google-fc-%d", len(content))
					if currentToolCall == nil || currentToolCall.ID != id {
						currentToolCall = &GoogleToolCall{
							ID:   id,
							Name: part.FunctionCall.Name,
						}
						toolCalls[len(content)] = currentToolCall

						events <- StreamEvent{
							Type:         StreamEventToolCallStart,
							ContentIndex: len(content),
							ID:           id,
							Name:         part.FunctionCall.Name,
						}
					}

					// Serialize args
					argsBytes, _ := json.Marshal(part.FunctionCall.Args)
					argsStr := string(argsBytes)

					events <- StreamEvent{
						Type:         StreamEventToolCallDelta,
						ContentIndex: len(content),
						ID:           id,
						Name:         part.FunctionCall.Name,
						Delta:        argsStr,
					}

					if currentToolCall.Arguments == "" {
						currentToolCall.Arguments = argsStr
					} else {
						currentToolCall.Arguments += argsStr
					}
				}
			}
		}
	}

	// Build final content
	if len(content) == 0 {
		stopReason = types.StopReasonToolUse
	}

	// End any open tool calls
	for _, tc := range toolCalls {
		events <- StreamEvent{
			Type:         StreamEventToolCallEnd,
			ContentIndex: 0,
			ID:           tc.ID,
		}
		content = append(content, types.ToolCallContent(tc.ID, tc.Name, json.RawMessage(tc.Arguments)))
	}

	// Build final message
	msg := types.NewAssistantMessage(content, stopReason)
	msg.Model = model
	msg.Provider = "google"
	msg.Usage = usage

	events <- StreamEvent{
		Type:    StreamEventDone,
		Message: &msg,
	}

	return nil
}

func buildGoogleRequest(config StreamConfig) GoogleRequest {
	// Convert messages to Google format
	contents := make([]GoogleContent, 0, len(config.Messages))
	for _, msg := range config.Messages {
		parts := make([]GooglePart, 0)

		for _, c := range msg.Content {
			switch c.Type {
			case types.ContentTypeText:
				parts = append(parts, GooglePart{Text: c.Text})
			case types.ContentTypeToolCall:
				argsMap := make(map[string]any)
				_ = json.Unmarshal(c.Arguments, &argsMap)
				parts = append(parts, GooglePart{
					FunctionCall: &GoogleFunctionCall{
						Name: c.Name,
						Args: argsMap,
					},
				})
			}
		}

		role := "user"
		if msg.Role == types.RoleAssistant {
			role = "model"
		}

		contents = append(contents, GoogleContent{
			Role:  role,
			Parts: parts,
		})
	}

	// System prompt
	var systemInstruction *GooglePart
	if config.SystemPrompt != "" {
		systemInstruction = &GooglePart{Text: config.SystemPrompt}
	}

	// Tools
	var tools []GoogleTool
	if len(config.Tools) > 0 {
		for _, t := range config.Tools {
			tools = append(tools, GoogleTool{
				Function: GoogleFunctionDeclaration{
					Name:        t.Name,
					Description: t.Description,
					Parameters:  t.Parameters,
				},
			})
		}
	}

	// Generation config
	var genConfig *GoogleGenerationConfig
	if config.Temperature != nil || config.MaxTokens != nil {
		genConfig = &GoogleGenerationConfig{}
		if config.Temperature != nil {
			genConfig.Temperature = config.Temperature
		}
		if config.MaxTokens != nil {
			genConfig.MaxOutputTokens = config.MaxTokens
		}
	}

	return GoogleRequest{
		Contents:          contents,
		SystemInstruction: systemInstruction,
		Tools:             tools,
		GenerationConfig:  genConfig,
	}
}

func isSuccess(code int) bool {
	return code >= 200 && code < 300
}
