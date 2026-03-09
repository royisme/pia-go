package skills

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Skill represents a loaded skill with its metadata
type Skill struct {
	Name        string
	Description string
	FilePath    string
	BaseDir     string
	Source      string
}

// SkillSet is a collection of loaded skills
type SkillSet struct {
	skills []Skill
}

// SkillError represents errors during skill loading
type SkillError struct {
	Path  string
	Cause string
}

func (e *SkillError) Error() string {
	return "IO error reading " + e.Path + ": " + e.Cause
}

// Load skills from multiple directories
func Load(dirs []string) (*SkillSet, error) {
	byName := make(map[string]Skill)

	for i, dir := range dirs {
		dir = expandTilde(dir)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		source := "dir:" + strconv.Itoa(i)
		skills, err := loadSkillsFromDir(dir, source)
		if err != nil {
			return nil, err
		}
		for _, skill := range skills {
			byName[skill.Name] = skill
		}
	}

	skills := make([]Skill, 0, len(byName))
	for _, skill := range byName {
		skills = append(skills, skill)
	}

	// Sort by name
	for i := 0; i < len(skills)-1; i++ {
		for j := i + 1; j < len(skills); j++ {
			if skills[i].Name > skills[j].Name {
				skills[i], skills[j] = skills[j], skills[i]
			}
		}
	}

	return &SkillSet{skills: skills}, nil
}

// LoadDir loads skills from a single directory with a custom source label
func LoadDir(dir, source string) (*SkillSet, error) {
	dir = expandTilde(dir)
	skills, err := loadSkillsFromDir(dir, source)
	if err != nil {
		return nil, err
	}
	return &SkillSet{skills: skills}, nil
}

// Empty creates an empty skill set
func Empty() *SkillSet {
	return &SkillSet{skills: make([]Skill, 0)}
}

// Merge another skill set into this one
func (s *SkillSet) Merge(other *SkillSet) {
	byName := make(map[string]Skill)
	for _, skill := range s.skills {
		byName[skill.Name] = skill
	}
	for _, skill := range other.skills {
		byName[skill.Name] = skill
	}

	s.skills = make([]Skill, 0, len(byName))
	for _, skill := range byName {
		s.skills = append(s.skills, skill)
	}

	// Sort
	for i := 0; i < len(s.skills)-1; i++ {
		for j := i + 1; j < len(s.skills); j++ {
			if s.skills[i].Name > s.skills[j].Name {
				s.skills[i], s.skills[j] = s.skills[j], s.skills[i]
			}
		}
	}
}

// Skills returns all loaded skills
func (s *SkillSet) Skills() []Skill {
	return s.skills
}

// Len returns the number of loaded skills
func (s *SkillSet) Len() int {
	return len(s.skills)
}

// IsEmpty returns true if no skills are loaded
func (s *SkillSet) IsEmpty() bool {
	return len(s.skills) == 0
}

// FormatForPrompt formats skills for inclusion in a system prompt
// Uses XML format per the AgentSkills standard
func (s *SkillSet) FormatForPrompt() string {
	if len(s.skills) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("<available_skills>\n")
	for _, skill := range s.skills {
		sb.WriteString("  <skill>\n")
		sb.WriteString("    <name>" + xmlEscape(skill.Name) + "</name>\n")
		sb.WriteString("    <description>" + xmlEscape(skill.Description) + "</description>\n")
		sb.WriteString("    <location>" + xmlEscape(skill.FilePath) + "</location>\n")
		sb.WriteString("  </skill>\n")
	}
	sb.WriteString("</available_skills>")
	return sb.String()
}

func loadSkillsFromDir(dir, source string) ([]Skill, error) {
	var skills []Skill

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, &SkillError{Path: dir, Cause: err.Error()}
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		skillDir := filepath.Join(dir, entry.Name())
		skillMD := filepath.Join(skillDir, "SKILL.md")

		if _, err := os.Stat(skillMD); os.IsNotExist(err) {
			continue
		}

		content, err := os.ReadFile(skillMD)
		if err != nil {
			return nil, &SkillError{Path: skillMD, Cause: err.Error()}
		}

		name, description, err := parseFrontmatter(string(content), skillMD)
		if err != nil {
			return nil, err
		}

		// Use directory name if frontmatter name doesn't match
		finalName := name
		if name != entry.Name() {
			finalName = entry.Name()
		}

		baseDir, _ := filepath.Abs(skillDir)
		filePath := filepath.Join(baseDir, "SKILL.md")

		skills = append(skills, Skill{
			Name:        finalName,
			Description: description,
			FilePath:    filePath,
			BaseDir:     baseDir,
			Source:      source,
		})
	}

	// Sort by name
	for i := 0; i < len(skills)-1; i++ {
		for j := i + 1; j < len(skills); j++ {
			if skills[i].Name > skills[j].Name {
				skills[i], skills[j] = skills[j], skills[i]
			}
		}
	}

	return skills, nil
}

func parseFrontmatter(content, path string) (string, string, error) {
	trimmed := strings.TrimLeft(content, " \t\n\r")
	if !strings.HasPrefix(trimmed, "---") {
		return "", "", &SkillError{Path: path, Cause: "missing opening ---"}
	}

	afterOpen := trimmed[3:]
	endIdx := strings.Index(afterOpen, "\n---")
	if endIdx == -1 {
		return "", "", &SkillError{Path: path, Cause: "missing closing ---"}
	}

	yamlBlock := afterOpen[:endIdx]

	var name, description string
	for _, line := range strings.Split(yamlBlock, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "name:") {
			name = unquote(strings.TrimSpace(strings.TrimPrefix(line, "name:")))
		} else if strings.HasPrefix(line, "description:") {
			description = unquote(strings.TrimSpace(strings.TrimPrefix(line, "description:")))
		}
	}

	if name == "" {
		return "", "", &SkillError{Path: path, Cause: "missing required field: name"}
	}
	if description == "" {
		return "", "", &SkillError{Path: path, Cause: "missing required field: description"}
	}

	return name, description, nil
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	s = strings.ReplaceAll(s, "'", "&apos;")
	return s
}

func expandTilde(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}
