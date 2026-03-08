package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAndFormatSkills(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "git")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: git\ndescription: Git helper\n---\n\nUse git carefully.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := Load([]string{root})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if set.Len() != 1 {
		t.Fatalf("expected 1 skill, got %d", set.Len())
	}
	formatted := set.FormatForPrompt()
	if !strings.Contains(formatted, "<available_skills>") || !strings.Contains(formatted, "Git helper") {
		t.Fatalf("unexpected formatted prompt: %s", formatted)
	}
}
