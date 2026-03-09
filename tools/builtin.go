package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/types"
)

const (
	bashMaxOutputBytes = 256 * 1024
	readFileMaxBytes   = 1024 * 1024
	listFilesMaxResult = 200
	listFilesTimeout   = 10 * time.Second
	searchMaxResults   = 50
	searchTimeout      = 30 * time.Second
)

var bashTimeout = 120 * time.Second

var bashDenyPatterns = []string{
	"rm -rf /",
	"rm -rf /*",
	"mkfs",
	"dd if=",
	":(){:|:&};:",
}

// Globals returns all built-in tools.
func Globals() []types.AgentTool {
	return []types.AgentTool{
		BashTool(),
		ReadFileTool(),
		WriteFileTool(),
		EditFileTool(),
		ListFilesTool(),
		SearchFileTool(),
	}
}

// BashTool executes shell commands.
func BashTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"command": map[string]any{
				"type":        "string",
				"description": "The shell command to execute",
			},
			"workdir": map[string]any{
				"type":        "string",
				"description": "Working directory (optional, defaults to current)",
			},
		},
		"required": []string{"command"},
	})

	return provider.NewTool("bash", "Execute Command",
		"Execute a bash command and return stdout/stderr. Use for running scripts, checking system state, and other repo-local shell work.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Command string `json:"command"`
				Workdir string `json:"workdir"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}

			command := strings.TrimSpace(args.Command)
			if command == "" {
				return types.ErrorToolResult("missing 'command' parameter"), types.NewToolInvalidArgsError("missing 'command' parameter")
			}
			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}
			for _, pattern := range bashDenyPatterns {
				if strings.Contains(command, pattern) {
					msg := fmt.Sprintf("Command blocked by safety policy: contains '%s'. This pattern is denied for safety.", pattern)
					return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
				}
			}

			execCtx, cancel := context.WithTimeout(context.Background(), bashTimeout)
			defer cancel()
			stopWatcher := make(chan struct{})
			defer close(stopWatcher)
			go watchCancellation(execCtx, ctx.Cancel, cancel, stopWatcher)

			cmd := exec.CommandContext(execCtx, "bash", "-c", command)
			if args.Workdir != "" {
				workdir, err := resolveToolPath(args.Workdir)
				if err != nil {
					return types.ErrorToolResult(err.Error()), types.NewToolFailedError(err.Error())
				}
				cmd.Dir = workdir
			}

			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			err := cmd.Run()
			if ctx.Cancel.IsCancelled() || errors.Is(execCtx.Err(), context.Canceled) {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}
			if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
				msg := fmt.Sprintf("Command timed out after %ds", int(bashTimeout.Seconds()))
				return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
			}

			stdoutText, stdoutTruncated := truncateString(stdout.String(), bashMaxOutputBytes)
			stderrText, stderrTruncated := truncateString(stderr.String(), bashMaxOutputBytes)
			exitCode := 0
			if cmd.ProcessState != nil {
				exitCode = cmd.ProcessState.ExitCode()
			}

			output := formatCommandOutput(exitCode, stdoutText, stderrText)
			result := types.ToolResult{
				Content: []types.Content{types.TextContent(strings.TrimSpace(output))},
				Details: mustJSON(map[string]any{
					"exit_code":          exitCode,
					"success":            err == nil,
					"stdout_truncated":   stdoutTruncated,
					"stderr_truncated":   stderrTruncated,
					"combined_truncated": stdoutTruncated || stderrTruncated,
				}),
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Executed: %s", command))
			}

			return result, nil
		},
	)
}

// ReadFileTool reads file contents.
func ReadFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Path to the file to read",
			},
			"offset": map[string]any{
				"type":        "number",
				"description": "Line number to start reading from (1-indexed, optional)",
			},
			"limit": map[string]any{
				"type":        "number",
				"description": "Maximum number of lines to read (optional)",
			},
		},
		"required": []string{"path"},
	})

	return provider.NewTool("read_file", "Read File",
		"Read a file with optional offset/limit. Text files are returned with stable line numbers to support precise follow-up edits.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path   string `json:"path"`
				Offset *int   `json:"offset"`
				Limit  *int   `json:"limit"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}
			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}

			path, err := resolveToolPath(args.Path)
			if err != nil {
				return types.ErrorToolResult(err.Error()), types.NewToolFailedError(err.Error())
			}
			info, err := os.Stat(path)
			if err != nil {
				return types.ErrorToolResult("Cannot access " + path + ": " + err.Error()), types.NewToolFailedError("Cannot access " + path + ": " + err.Error())
			}
			if !info.Mode().IsRegular() {
				msg := fmt.Sprintf("Cannot read %s: not a regular file", path)
				return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
			}
			if info.Size() > readFileMaxBytes {
				msg := fmt.Sprintf("File too large (%d bytes, max %d). Use offset/limit for partial reads.", info.Size(), readFileMaxBytes)
				return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
			}

			content, err := os.ReadFile(path)
			if err != nil {
				return types.ErrorToolResult("Cannot read " + path + ": " + err.Error()), types.NewToolFailedError("Cannot read " + path + ": " + err.Error())
			}

			lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
			if len(lines) > 0 && lines[len(lines)-1] == "" {
				lines = lines[:len(lines)-1]
			}
			total := len(lines)

			start := 0
			if args.Offset != nil && *args.Offset > 0 {
				start = min(*args.Offset-1, total)
			}
			end := total
			if args.Limit != nil && *args.Limit >= 0 {
				end = min(start+*args.Limit, total)
			}

			header := fmt.Sprintf("[%d lines]", total)
			if start > 0 || end < total {
				header = fmt.Sprintf("[Lines %d-%d of %d]", start+1, end, total)
			}

			var body string
			if start < end {
				numbered := make([]string, 0, end-start)
				for i, line := range lines[start:end] {
					numbered = append(numbered, fmt.Sprintf("%4d | %s", start+i+1, line))
				}
				body = strings.Join(numbered, "\n")
			}

			text := header
			if body != "" {
				text += "\n" + body
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Read %d lines from %s", end-start, path))
			}

			return types.ToolResult{
				Content: []types.Content{types.TextContent(text)},
				Details: mustJSON(map[string]any{"path": path}),
			}, nil
		},
	)
}

// WriteFileTool writes content to a file.
func WriteFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Path to the file to write",
			},
			"content": map[string]any{
				"type":        "string",
				"description": "Content to write to the file",
			},
		},
		"required": []string{"path", "content"},
	})

	return provider.NewTool("write_file", "Write File",
		"Write content to a file. Creates the file if it doesn't exist, overwrites if it does, and creates parent directories automatically.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}
			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}

			path, err := resolveToolPath(args.Path)
			if err != nil {
				return types.ErrorToolResult(err.Error()), types.NewToolFailedError(err.Error())
			}

			dir := filepath.Dir(path)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return types.ErrorToolResult("Cannot create directory: " + err.Error()), types.NewToolFailedError("Cannot create directory: " + err.Error())
			}
			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}
			if err := os.WriteFile(path, []byte(args.Content), 0o644); err != nil {
				return types.ErrorToolResult("Error writing file: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Wrote %d bytes to %s", len(args.Content), path))
			}

			return types.ToolResult{
				Content: []types.Content{types.TextContent(fmt.Sprintf("Wrote %d bytes to %s", len(args.Content), path))},
				Details: mustJSON(map[string]any{"path": path, "bytes": len(args.Content)}),
			}, nil
		},
	)
}

// editFuzzyHint returns up to 3 lines from content that share significant
// words with the first line of oldText, to help users locate the right text.
func editFuzzyHint(content, oldText string) string {
	firstLine := strings.TrimSpace(strings.SplitN(oldText, "\n", 2)[0])
	if firstLine == "" {
		return ""
	}
	// Collect words (length >= 3) from the first line of oldText as search tokens.
	words := strings.FieldsFunc(strings.ToLower(firstLine), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_'
	})
	var tokens []string
	for _, w := range words {
		if len(w) >= 3 {
			tokens = append(tokens, w)
		}
	}
	if len(tokens) == 0 {
		return ""
	}
	var matches []string
	for _, line := range strings.Split(content, "\n") {
		lower := strings.ToLower(line)
		for _, tok := range tokens {
			if strings.Contains(lower, tok) {
				matches = append(matches, strings.TrimSpace(line))
				break
			}
		}
		if len(matches) == 3 {
			break
		}
	}
	if len(matches) == 0 {
		return ""
	}
	return strings.Join(matches, "\n")
}

// EditFileTool edits a file by replacing exact text.
func EditFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Path to the file to edit",
			},
			"old_text": map[string]any{
				"type":        "string",
				"description": "Exact text to replace (must match exactly including whitespace and indentation)",
			},
			"new_text": map[string]any{
				"type":        "string",
				"description": "Replacement text",
			},
		},
		"required": []string{"path", "old_text", "new_text"},
	})

	return provider.NewTool("edit_file", "Edit File",
		"Edit a file by replacing the first exact occurrence of old_text with new_text. Matching is exact, including whitespace and indentation. Returns an error with similar lines if old_text is not found, or an ambiguity error if old_text appears more than once.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path    string `json:"path"`
				OldText string `json:"old_text"`
				NewText string `json:"new_text"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}
			if args.OldText == "" {
				return types.ErrorToolResult("missing 'old_text' parameter"), types.NewToolInvalidArgsError("missing 'old_text' parameter")
			}
			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}

			path, err := resolveToolPath(args.Path)
			if err != nil {
				return types.ErrorToolResult(err.Error()), types.NewToolFailedError(err.Error())
			}
			content, err := os.ReadFile(path)
			if err != nil {
				msg := fmt.Sprintf("Cannot read %s: %v. Use write_file to create new files.", path, err)
				return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
			}

			contentStr := string(content)
			count := strings.Count(contentStr, args.OldText)
			if count == 0 {
				msg := "old_text not found in file"
				if hint := editFuzzyHint(contentStr, args.OldText); hint != "" {
					msg += ". Similar lines found:\n" + hint
				}
				return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
			}
			if count > 1 {
				msg := fmt.Sprintf("old_text is ambiguous: found %d occurrences. Provide more surrounding context to make it unique.", count)
				return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
			}

			newContent := strings.Replace(contentStr, args.OldText, args.NewText, 1)
			if err := os.WriteFile(path, []byte(newContent), 0o644); err != nil {
				return types.ErrorToolResult("Error writing file: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Replaced text in %s", path))
			}

			return types.ToolResult{
				Content: []types.Content{types.TextContent(fmt.Sprintf("Replaced 1 occurrence in %s", path))},
				Details: mustJSON(map[string]any{"path": path, "replacements": 1}),
			}, nil
		},
	)
}

// ListFilesTool lists files in a directory.
func ListFilesTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Directory path to list",
			},
			"recursive": map[string]any{
				"type":        "boolean",
				"description": "Whether to list recursively (optional, defaults to false)",
			},
		},
	})

	return provider.NewTool("list_files", "List Files",
		"List files and directories in a given path with bounded output.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path      string `json:"path"`
				Recursive *bool  `json:"recursive"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}
			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}

			path := args.Path
			if strings.TrimSpace(path) == "" {
				path = "."
			}
			path, err := resolveToolPath(path)
			if err != nil {
				return types.ErrorToolResult(err.Error()), types.NewToolFailedError(err.Error())
			}
			info, err := os.Stat(path)
			if err != nil {
				return types.ErrorToolResult("Error listing directory: " + err.Error()), types.NewToolFailedError(err.Error())
			}
			if !info.IsDir() {
				msg := fmt.Sprintf("Directory not found: %s", path)
				return types.ErrorToolResult(msg), types.NewToolFailedError(msg)
			}

			recursive := args.Recursive != nil && *args.Recursive
			deadline := time.Now().Add(listFilesTimeout)
			entries := make([]string, 0, listFilesMaxResult)
			truncated := false

			appendEntry := func(name string) bool {
				entries = append(entries, name)
				if len(entries) >= listFilesMaxResult {
					truncated = true
					return false
				}
				return true
			}

			if recursive {
				err = filepath.WalkDir(path, func(current string, d fs.DirEntry, walkErr error) error {
					if walkErr != nil {
						return walkErr
					}
					if ctx.Cancel.IsCancelled() {
						return errToolCancelled
					}
					if time.Now().After(deadline) {
						return errToolTimeout
					}
					rel, relErr := filepath.Rel(path, current)
					if relErr != nil {
						return relErr
					}
					if rel == "." {
						return nil
					}
					base := filepath.Base(current)
					if d.IsDir() && isNoiseDir(base) {
						return filepath.SkipDir
					}
					if !appendEntry(rel) {
						return errToolTruncated
					}
					return nil
				})
			} else {
				ents, readErr := os.ReadDir(path)
				if readErr != nil {
					return types.ErrorToolResult("Error listing directory: " + readErr.Error()), types.NewToolFailedError(readErr.Error())
				}
				for _, entry := range ents {
					if ctx.Cancel.IsCancelled() {
						return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
					}
					if time.Now().After(deadline) {
						return types.ErrorToolResult("Listing timed out"), types.NewToolFailedError("Listing timed out")
					}
					if !appendEntry(entry.Name()) {
						break
					}
				}
			}

			switch {
			case err == nil || errors.Is(err, errToolTruncated):
			case errors.Is(err, errToolCancelled):
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			case errors.Is(err, errToolTimeout):
				return types.ErrorToolResult("Listing timed out"), types.NewToolFailedError("Listing timed out")
			default:
				return types.ErrorToolResult("Error listing files: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			sort.Strings(entries)
			text := formatBoundedList(entries, listFilesMaxResult, path, "files")

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Listed %d entries in %s", len(entries), path))
			}

			return types.ToolResult{
				Content: []types.Content{types.TextContent(text)},
				Details: mustJSON(map[string]any{"total": len(entries), "truncated": truncated || errors.Is(err, errToolTruncated)}),
			}, nil
		},
	)
}

// SearchFileTool searches for a pattern in files.
func SearchFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Directory path to search in (optional, defaults to current directory)",
			},
			"pattern": map[string]any{
				"type":        "string",
				"description": "Pattern to search for (grep-style)",
			},
			"include": map[string]any{
				"type":        "string",
				"description": "File pattern to include (e.g., '*.go')",
			},
			"case_sensitive": map[string]any{
				"type":        "boolean",
				"description": "Case sensitive search (default false)",
			},
		},
		"required": []string{"pattern"},
	})

	return provider.NewTool("search", "Search Files",
		"Search for a pattern in files using ripgrep or grep. Returns matching lines with paths and line numbers.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path          string `json:"path"`
				Pattern       string `json:"pattern"`
				Include       string `json:"include"`
				CaseSensitive bool   `json:"case_sensitive"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}
			if strings.TrimSpace(args.Pattern) == "" {
				return types.ErrorToolResult("missing 'pattern' parameter"), types.NewToolInvalidArgsError("missing 'pattern' parameter")
			}
			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}

			searchPath := "."
			if strings.TrimSpace(args.Path) != "" {
				searchPath = args.Path
			}
			searchPath, err := resolveToolPath(searchPath)
			if err != nil {
				return types.ErrorToolResult(err.Error()), types.NewToolFailedError(err.Error())
			}

			cmdName, cmdArgs := buildSearchCommand(args.Pattern, searchPath, args.Include, args.CaseSensitive)
			execCtx, cancel := context.WithTimeout(context.Background(), searchTimeout)
			defer cancel()
			stopWatcher := make(chan struct{})
			defer close(stopWatcher)
			go watchCancellation(execCtx, ctx.Cancel, cancel, stopWatcher)

			cmd := exec.CommandContext(execCtx, cmdName, cmdArgs...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			err = cmd.Run()
			if ctx.Cancel.IsCancelled() || errors.Is(execCtx.Err(), context.Canceled) {
				return types.ErrorToolResult("Cancelled"), &types.ToolError{Cancelled: true}
			}
			if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
				return types.ErrorToolResult("Search timed out"), types.NewToolFailedError("Search timed out")
			}

			stderrText := strings.TrimSpace(stderr.String())
			stdoutText := strings.TrimSpace(stdout.String())
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				exitCode := exitErr.ExitCode()
				if exitCode == 1 && stdoutText == "" && stderrText == "" {
					return types.ToolResult{
						Content: []types.Content{types.TextContent(fmt.Sprintf("No matches found for '%s'", args.Pattern))},
						Details: mustJSON(map[string]any{"matches": 0}),
					}, nil
				}
				if exitCode != 1 {
					msg := stderrText
					if msg == "" {
						msg = exitErr.Error()
					}
					return types.ErrorToolResult("Search error: " + msg), types.NewToolFailedError("Search error: " + msg)
				}
			}
			if err != nil {
				msg := err.Error()
				if stderrText != "" {
					msg = stderrText
				}
				return types.ErrorToolResult("Search failed: " + msg), types.NewToolFailedError("Search failed: " + msg)
			}

			if stdoutText == "" {
				return types.ToolResult{
					Content: []types.Content{types.TextContent(fmt.Sprintf("No matches found for '%s'", args.Pattern))},
					Details: mustJSON(map[string]any{"matches": 0}),
				}, nil
			}

			lines := strings.Split(stdoutText, "\n")
			matchCount := len(lines)
			var text string
			if matchCount >= searchMaxResults {
				text = fmt.Sprintf("%s\n... (showing first %d matches)", stdoutText, searchMaxResults)
			} else {
				text = fmt.Sprintf("%s\n(%d matches)", stdoutText, matchCount)
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Searched for '%s' in %s", args.Pattern, searchPath))
			}

			return types.ToolResult{
				Content: []types.Content{types.TextContent(text)},
				Details: mustJSON(map[string]any{"matches": matchCount}),
			}, nil
		},
	)
}

var (
	errToolCancelled = errors.New("tool cancelled")
	errToolTimeout   = errors.New("tool timeout")
	errToolTruncated = errors.New("tool output truncated")
)

func resolveToolPath(path string) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(path))
	if cleaned == "" || cleaned == "." && strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("path is required")
	}
	if filepath.IsAbs(cleaned) {
		return cleaned, nil
	}
	root, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("cannot resolve working directory: %w", err)
	}
	resolved := filepath.Join(root, cleaned)
	rel, err := filepath.Rel(root, resolved)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes working directory: %s", path)
	}
	return resolved, nil
}

func truncateString(input string, maxBytes int) (string, bool) {
	if len(input) <= maxBytes {
		return input, false
	}
	truncated := input[:maxBytes]
	return truncated + "\n... (output truncated)", true
}

func formatCommandOutput(exitCode int, stdout, stderr string) string {
	if strings.TrimSpace(stderr) == "" {
		return fmt.Sprintf("Exit code: %d\n%s", exitCode, stdout)
	}
	return fmt.Sprintf("Exit code: %d\nSTDOUT:\n%s\nSTDERR:\n%s", exitCode, stdout, stderr)
}

func watchCancellation(execCtx context.Context, token types.CancellationToken, cancel context.CancelFunc, stop <-chan struct{}) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-execCtx.Done():
			return
		case <-stop:
			return
		case <-ticker.C:
			if token.IsCancelled() {
				cancel()
				return
			}
		}
	}
}

func mustJSON(v any) json.RawMessage {
	data, _ := json.Marshal(v)
	return data
}

func isNoiseDir(name string) bool {
	switch name {
	case ".git", "node_modules", "target":
		return true
	default:
		return false
	}
}

func formatBoundedList(entries []string, maxResults int, path, noun string) string {
	total := len(entries)
	if total == 0 {
		return fmt.Sprintf("No %s found in %s", noun, path)
	}
	if total >= maxResults {
		return fmt.Sprintf("%s\n\n... (%d %s, showing first %d)", strings.Join(entries, "\n"), total, noun, maxResults)
	}
	return fmt.Sprintf("%s\n\n(%d %s)", strings.Join(entries, "\n"), total, noun)
}

func whichExists(name string) bool {
	cmd := exec.Command("which", name)
	return cmd.Run() == nil
}

func buildSearchCommand(pattern, path, include string, caseSensitive bool) (string, []string) {
	if whichExists("rg") {
		args := []string{"--line-number", "--no-heading", fmt.Sprintf("--max-count=%d", searchMaxResults)}
		if !caseSensitive {
			args = append(args, "--ignore-case")
		}
		if include != "" {
			args = append(args, fmt.Sprintf("--glob=%s", include))
		}
		args = append(args, pattern, path)
		return "rg", args
	}

	args := []string{"-rn", "-m", fmt.Sprintf("%d", searchMaxResults)}
	if !caseSensitive {
		args = append(args, "-i")
	}
	if include != "" {
		args = append(args, "--include", include)
	}
	args = append(args, pattern, path)
	return "grep", args
}
