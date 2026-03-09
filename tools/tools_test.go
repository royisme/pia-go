package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yologdev/yoagent/types"
)

func testCtx(name string) types.ToolContext {
	return types.ToolContext{ToolName: name, ToolCallID: "call-1", Cancel: types.NewCancellationToken()}
}

func TestReadWriteEditAndSearchTools(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "nested", "file.txt")

	writeArgs, _ := json.Marshal(map[string]any{"path": file, "content": "hello world\nsecond line"})
	writeResult, err := WriteFileTool().Execute(writeArgs, testCtx("write_file"))
	if err != nil || !strings.Contains(writeResult.Content[0].Text, "Wrote") {
		t.Fatalf("write failed: %v %#v", err, writeResult)
	}

	readArgs, _ := json.Marshal(map[string]any{"path": file, "offset": 1, "limit": 1})
	readResult, err := ReadFileTool().Execute(readArgs, testCtx("read_file"))
	if err != nil || !strings.Contains(readResult.Content[0].Text, "   1 | hello world") {
		t.Fatalf("read failed: %v %#v", err, readResult)
	}

	editArgs, _ := json.Marshal(map[string]any{"path": file, "oldText": "hello world", "newText": "updated"})
	_, err = EditFileTool().Execute(editArgs, testCtx("edit_file"))
	if err != nil {
		t.Fatalf("edit failed: %v", err)
	}
	bytes, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(bytes), "updated") {
		t.Fatalf("expected updated file contents")
	}

	searchArgs, _ := json.Marshal(map[string]any{"pattern": "updated", "path": root})
	searchResult, err := SearchFileTool().Execute(searchArgs, testCtx("search"))
	if err != nil || !strings.Contains(searchResult.Content[0].Text, "updated") {
		t.Fatalf("search failed: %v %#v", err, searchResult)
	}
	if got := SearchFileTool().Name(); got != "search" {
		t.Fatalf("expected search tool name, got %q", got)
	}
}

func TestBashToolTimeoutAndTruncation(t *testing.T) {
	oldTimeout := bashTimeout
	bashTimeout = 100 * time.Millisecond
	defer func() { bashTimeout = oldTimeout }()

	timeoutArgs, _ := json.Marshal(map[string]any{"command": "sleep 130"})
	_, err := BashTool().Execute(timeoutArgs, testCtx("bash"))
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}

	truncateArgs, _ := json.Marshal(map[string]any{"command": "perl -e 'print \"a\" x 300000'"})
	result, err := BashTool().Execute(truncateArgs, testCtx("bash"))
	if err != nil {
		t.Fatalf("expected truncated output, got err %v", err)
	}
	text := result.Content[0].Text
	if !strings.Contains(text, "Exit code: 0") || !strings.Contains(text, "output truncated") {
		t.Fatalf("expected exit code and truncation marker, got %q", text)
	}
}

func TestRelativePathTraversalIsRejected(t *testing.T) {
	args, _ := json.Marshal(map[string]any{"path": "../outside.txt", "content": "nope"})
	_, err := WriteFileTool().Execute(args, testCtx("write_file"))
	if err == nil || !strings.Contains(err.Error(), "escapes working directory") {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
}

func TestListFilesTruncatesLargeRecursiveOutput(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 220; i++ {
		name := filepath.Join(root, "dir", time.Now().Add(time.Duration(i)*time.Nanosecond).Format("150405.000000000")+".txt")
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatalf("mkdir failed: %v", err)
		}
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatalf("write failed: %v", err)
		}
	}
	args, _ := json.Marshal(map[string]any{"path": root, "recursive": true})
	result, err := ListFilesTool().Execute(args, testCtx("list_files"))
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if !strings.Contains(result.Content[0].Text, "showing first 200") {
		t.Fatalf("expected truncation notice, got %q", result.Content[0].Text)
	}
}
