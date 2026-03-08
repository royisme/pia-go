package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	if err != nil || !strings.Contains(writeResult.Content[0].Text, "Successfully wrote") {
		t.Fatalf("write failed: %v %#v", err, writeResult)
	}

	readArgs, _ := json.Marshal(map[string]any{"path": file, "offset": 1, "limit": 1})
	readResult, err := ReadFileTool().Execute(readArgs, testCtx("read_file"))
	if err != nil || !strings.Contains(readResult.Content[0].Text, "hello world") {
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
}
