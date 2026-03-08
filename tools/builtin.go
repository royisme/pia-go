package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/yologdev/yoagent/provider"
	"github.com/yologdev/yoagent/types"
)

// Globals returns all built-in tools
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

// BashTool executes shell commands
func BashTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"command": map[string]interface{}{
				"type":        "string",
				"description": "The shell command to execute",
			},
			"workdir": map[string]interface{}{
				"type":        "string",
				"description": "Working directory (optional, defaults to current)",
			},
		},
		"required": []string{"command"},
	})

	return provider.NewTool("bash", "Execute Shell Command",
		"Execute a shell command and return the output. Use for file operations, running scripts, git commands, etc.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Command string `json:"command"`
				Workdir string `json:"workdir"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}

			if ctx.Cancel.IsCancelled() {
				return types.ErrorToolResult("Cancelled"), types.NewToolFailedError("Cancelled")
			}

			cmd := exec.Command("bash", "-c", args.Command)
			if args.Workdir != "" {
				cmd.Dir = args.Workdir
			}

			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			err := cmd.Run()

			output := stdout.String()
			if stderr.String() != "" {
				output += "\nSTDERR: " + stderr.String()
			}

			if err != nil {
				output += fmt.Sprintf("\nExit code: %d", cmd.ProcessState.ExitCode())
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Executed: %s", args.Command))
			}

			return types.TextToolResult(strings.TrimSpace(output)), nil
		},
	)
}

// ReadFileTool reads file contents
func ReadFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Path to the file to read",
			},
			"offset": map[string]interface{}{
				"type":        "number",
				"description": "Line number to start reading from (1-indexed, optional)",
			},
			"limit": map[string]interface{}{
				"type":        "number",
				"description": "Maximum number of lines to read (optional)",
			},
		},
		"required": []string{"path"},
	})

	return provider.NewTool("read_file", "Read File",
		"Read the contents of a file. Supports text files. Use offset/limit for large files.",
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

			content, err := os.ReadFile(args.Path)
			if err != nil {
				return types.ErrorToolResult("Error reading file: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			lines := strings.Split(string(content), "\n")

			// Apply offset/limit
			start := 0
			if args.Offset != nil && *args.Offset > 0 {
				start = *args.Offset - 1
				if start >= len(lines) {
					return types.TextToolResult("(file is empty or offset beyond end)"), nil
				}
			}

			end := len(lines)
			if args.Limit != nil && *args.Limit > 0 {
				end = start + *args.Limit
				if end > len(lines) {
					end = len(lines)
				}
			}

			result := strings.Join(lines[start:end], "\n")

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Read %d lines from %s", end-start, args.Path))
			}

			return types.TextToolResult(result), nil
		},
	)
}

// WriteFileTool writes content to a file
func WriteFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Path to the file to write",
			},
			"content": map[string]interface{}{
				"type":        "string",
				"description": "Content to write to the file",
			},
		},
		"required": []string{"path", "content"},
	})

	return provider.NewTool("write_file", "Write File",
		"Write content to a file. Creates the file if it doesn't exist, overwrites if it does. Automatically creates parent directories.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}

			// Create parent directories
			dir := filepath.Dir(args.Path)
			if err := os.MkdirAll(dir, 0755); err != nil {
				return types.ErrorToolResult("Error creating directories: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			if err := os.WriteFile(args.Path, []byte(args.Content), 0644); err != nil {
				return types.ErrorToolResult("Error writing file: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Wrote %d bytes to %s", len(args.Content), args.Path))
			}

			return types.TextToolResult(fmt.Sprintf("Successfully wrote %d bytes to %s", len(args.Content), args.Path)), nil
		},
	)
}

// EditFileTool edits a file by replacing exact text
func EditFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Path to the file to edit",
			},
			"oldText": map[string]interface{}{
				"type":        "string",
				"description": "Exact text to find and replace (must match exactly)",
			},
			"newText": map[string]interface{}{
				"type":        "string",
				"description": "New text to replace the old text with",
			},
		},
		"required": []string{"path", "oldText", "newText"},
	})

	return provider.NewTool("edit_file", "Edit File",
		"Edit a file by replacing exact text. The oldText must match exactly (including whitespace). Use this for precise, surgical edits.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path    string `json:"path"`
				OldText string `json:"oldText"`
				NewText string `json:"newText"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}

			content, err := os.ReadFile(args.Path)
			if err != nil {
				return types.ErrorToolResult("Error reading file: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			contentStr := string(content)
			if !strings.Contains(contentStr, args.OldText) {
				return types.ErrorToolResult("oldText not found in file"), types.NewToolFailedError("oldText not found")
			}

			newContent := strings.Replace(contentStr, args.OldText, args.NewText, 1)

			if err := os.WriteFile(args.Path, []byte(newContent), 0644); err != nil {
				return types.ErrorToolResult("Error writing file: " + err.Error()), types.NewToolFailedError(err.Error())
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Replaced text in %s", args.Path))
			}

			return types.TextToolResult("Successfully edited file"), nil
		},
	)
}

// ListFilesTool lists files in a directory
func ListFilesTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Directory path to list",
			},
			"recursive": map[string]interface{}{
				"type":        "boolean",
				"description": "Whether to list recursively (optional, defaults to false)",
			},
		},
		"required": []string{"path"},
	})

	return provider.NewTool("list_files", "List Files",
		"List files and directories in a given path.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path      string `json:"path"`
				Recursive *bool  `json:"recursive"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}

			recursive := args.Recursive != nil && *args.Recursive

			var entries []string

			if recursive {
				err := filepath.Walk(args.Path, func(path string, info os.FileInfo, err error) error {
					if err != nil {
						return err
					}
					rel, _ := filepath.Rel(args.Path, path)
					entries = append(entries, rel)
					return nil
				})
				if err != nil {
					return types.ErrorToolResult("Error listing files: " + err.Error()), types.NewToolFailedError(err.Error())
				}
			} else {
				ents, err := os.ReadDir(args.Path)
				if err != nil {
					return types.ErrorToolResult("Error listing directory: " + err.Error()), types.NewToolFailedError(err.Error())
				}
				for _, e := range ents {
					entries = append(entries, e.Name())
				}
			}

			result := strings.Join(entries, "\n")

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Listed %d entries in %s", len(entries), args.Path))
			}

			return types.TextToolResult(result), nil
		},
	)
}

// SearchFileTool searches for a pattern in files
func SearchFileTool() types.AgentTool {
	schema, _ := json.Marshal(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Directory path to search in",
			},
			"pattern": map[string]interface{}{
				"type":        "string",
				"description": "Pattern to search for (grep-style)",
			},
			"include": map[string]interface{}{
				"type":        "string",
				"description": "File pattern to include (e.g., '*.go')",
			},
		},
		"required": []string{"path", "pattern"},
	})

	return provider.NewTool("search_file", "Search Files",
		"Search for a pattern in files using grep.",
		schema,
		func(params json.RawMessage, ctx types.ToolContext) (types.ToolResult, error) {
			var args struct {
				Path    string `json:"path"`
				Pattern string `json:"pattern"`
				Include string `json:"include"`
			}
			if err := json.Unmarshal(params, &args); err != nil {
				return types.ErrorToolResult("Invalid arguments: " + err.Error()), types.NewToolInvalidArgsError(err.Error())
			}

			cmdArgs := []string{"-rn", args.Pattern, args.Path}
			if args.Include != "" {
				cmdArgs = append([]string{"--include", args.Include}, cmdArgs...)
			}

			cmd := exec.Command("grep", cmdArgs...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			err := cmd.Run()
			output := stdout.String()

			if err != nil && stderr.String() == "" {
				// grep returns non-zero when no matches, which is OK
				output = "(no matches found)"
			} else if err != nil {
				return types.ErrorToolResult("Error searching: " + stderr.String()), types.NewToolFailedError(stderr.String())
			}

			if ctx.OnProgress != nil {
				ctx.OnProgress(fmt.Sprintf("Searched for '%s' in %s", args.Pattern, args.Path))
			}

			return types.TextToolResult(strings.TrimSpace(output)), nil
		},
	)
}
