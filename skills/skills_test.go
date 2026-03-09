package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createSkill(t *testing.T, dir, name, description string) {
	t.Helper()
	skillDir := filepath.Join(dir, name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n\n# " + name + "\n\nInstructions here.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSkillsFromDirectory(t *testing.T) {
	root := t.TempDir()
	createSkill(t, root, "weather", "Get current weather and forecasts.")
	createSkill(t, root, "git", "Git operations: commit, branch, merge.")

	set, err := Load([]string{root})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if set.Len() != 2 {
		t.Fatalf("expected 2 skills, got %d", set.Len())
	}
	if got := []string{set.Skills()[0].Name, set.Skills()[1].Name}; strings.Join(got, ",") != "git,weather" {
		t.Fatalf("unexpected skill order: %v", got)
	}
}

func TestFormatForPromptXML(t *testing.T) {
	root := t.TempDir()
	createSkill(t, root, "weather", "Get weather.")

	set, err := Load([]string{root})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}

	formatted := set.FormatForPrompt()
	if !strings.Contains(formatted, "<available_skills>") ||
		!strings.Contains(formatted, "<name>weather</name>") ||
		!strings.Contains(formatted, "<description>Get weather.</description>") ||
		!strings.Contains(formatted, "SKILL.md</location>") ||
		!strings.Contains(formatted, "</available_skills>") {
		t.Fatalf("unexpected formatted prompt: %s", formatted)
	}
}

func TestEmptyWhenNoSkills(t *testing.T) {
	set, err := Load([]string{t.TempDir()})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if !set.IsEmpty() {
		t.Fatalf("expected empty skill set")
	}
	if got := set.FormatForPrompt(); got != "" {
		t.Fatalf("expected empty prompt, got %q", got)
	}
}

func TestLaterDirsOverrideEarlier(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	createSkill(t, dir1, "weather", "Old description.")
	createSkill(t, dir2, "weather", "New description.")

	set, err := Load([]string{dir1, dir2})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if set.Len() != 1 {
		t.Fatalf("expected 1 skill, got %d", set.Len())
	}
	if got := set.Skills()[0].Description; got != "New description." {
		t.Fatalf("expected override description, got %q", got)
	}
	if got := set.Skills()[0].Source; got != "dir:1" {
		t.Fatalf("expected later directory source, got %q", got)
	}
}

func TestLoadUsesFullSourceIndex(t *testing.T) {
	var dirs []string
	for i := 0; i < 11; i++ {
		dirs = append(dirs, t.TempDir())
	}
	createSkill(t, dirs[10], "weather", "Weather from the 11th directory.")

	set, err := Load(dirs)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if set.Len() != 1 {
		t.Fatalf("expected 1 skill, got %d", set.Len())
	}
	if got := set.Skills()[0].Source; got != "dir:10" {
		t.Fatalf("expected source dir:10, got %q", got)
	}
}

func TestSkipsNonexistentDirs(t *testing.T) {
	set, err := Load([]string{"/nonexistent/path"})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if !set.IsEmpty() {
		t.Fatalf("expected empty skill set")
	}
}

func TestSkipsDirsWithoutSkillMD(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "not-a-skill"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "not-a-skill", "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	set, err := Load([]string{root})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if !set.IsEmpty() {
		t.Fatalf("expected empty skill set")
	}
}

func TestErrorOnMissingFrontmatter(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "bad-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# No frontmatter\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Load([]string{root}); err == nil {
		t.Fatalf("expected load to fail")
	}
}

func TestErrorOnMissingName(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "no-name")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\ndescription: Has desc but no name.\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Load([]string{root}); err == nil {
		t.Fatalf("expected load to fail")
	}
}

func TestErrorOnMissingDescription(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "no-desc")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: no-desc\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Load([]string{root}); err == nil {
		t.Fatalf("expected load to fail")
	}
}

func TestQuotedFrontmatterValues(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "quoted")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: \"quoted\"\ndescription: 'A quoted description.'\n---\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	set, err := Load([]string{root})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if got := set.Skills()[0].Name; got != "quoted" {
		t.Fatalf("expected quoted name, got %q", got)
	}
	if got := set.Skills()[0].Description; got != "A quoted description." {
		t.Fatalf("expected quoted description, got %q", got)
	}
}

func TestXMLEscaping(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "escape-test")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: escape-test\ndescription: Uses <tags> & \"quotes\"\n---\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	set, err := Load([]string{root})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	formatted := set.FormatForPrompt()
	if !strings.Contains(formatted, "&lt;tags&gt;") || !strings.Contains(formatted, "&amp;") || !strings.Contains(formatted, "&quot;quotes&quot;") {
		t.Fatalf("expected XML escaping, got %q", formatted)
	}
}

func TestMergeSkillSets(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	createSkill(t, dir1, "weather", "Weather v1.")
	createSkill(t, dir1, "git", "Git operations.")
	createSkill(t, dir2, "weather", "Weather v2.")
	createSkill(t, dir2, "docker", "Docker management.")

	set1, err := Load([]string{dir1})
	if err != nil {
		t.Fatalf("load set1 failed: %v", err)
	}
	set2, err := Load([]string{dir2})
	if err != nil {
		t.Fatalf("load set2 failed: %v", err)
	}
	set1.Merge(set2)

	if set1.Len() != 3 {
		t.Fatalf("expected 3 skills, got %d", set1.Len())
	}
	if got := []string{set1.Skills()[0].Name, set1.Skills()[1].Name, set1.Skills()[2].Name}; strings.Join(got, ",") != "docker,git,weather" {
		t.Fatalf("unexpected skill order: %v", got)
	}
	for _, skill := range set1.Skills() {
		if skill.Name == "weather" && skill.Description != "Weather v2." {
			t.Fatalf("expected merged weather description, got %q", skill.Description)
		}
	}
}

func TestLoadRealAgentSkillsFormat(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "nano-banana-pro")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := `---
name: nano-banana-pro
description: Generate or edit images via Gemini 3 Pro Image.
metadata:
  {
    "openclaw":
      {
        "emoji": "🍌",
        "requires": { "bins": ["uv"], "env": ["GEMINI_API_KEY"] },
      },
  }
---

# Nano Banana Pro

Use the bundled script to generate images.
`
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
	if got := set.Skills()[0].Name; got != "nano-banana-pro" {
		t.Fatalf("expected skill name nano-banana-pro, got %q", got)
	}
	if got := set.Skills()[0].Description; got != "Generate or edit images via Gemini 3 Pro Image." {
		t.Fatalf("expected skill description, got %q", got)
	}
}
