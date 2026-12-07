package parser

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// SkillFileName is the canonical manifest filename inside every skill directory.
const SkillFileName = "SKILL.md"

// Severity classifies frontmatter validation issues.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// ValidationIssue represents a single lint or schema finding on a skill.
type ValidationIssue struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Field    string   `json:"field,omitempty"`
	Message  string   `json:"message"`
}

// Frontmatter contains parsed metadata from SKILL.md YAML frontmatter.
type Frontmatter struct {
	Name          string         `yaml:"name" json:"name"`
	Description   string         `yaml:"description" json:"description"`
	License       string         `yaml:"license,omitempty" json:"license,omitempty"`
	Compatibility string         `yaml:"compatibility,omitempty" json:"compatibility,omitempty"`
	AllowedTools  string         `yaml:"allowed-tools,omitempty" json:"allowed_tools,omitempty"`
	Version       string         `yaml:"version,omitempty" json:"version,omitempty"`
	Author        string         `yaml:"author,omitempty" json:"author,omitempty"`
	Tags          []string       `yaml:"tags,omitempty" json:"tags,omitempty"`
	Metadata      map[string]any `yaml:"metadata,omitempty" json:"metadata,omitempty"`
	RawFields     map[string]any `yaml:"-" json:"raw_fields,omitempty"`
}

type flexibleString string

func (s *flexibleString) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var raw string
		if err := value.Decode(&raw); err != nil {
			return err
		}
		*s = flexibleString(strings.TrimSpace(raw))
		return nil
	case yaml.SequenceNode:
		var items []string
		if err := value.Decode(&items); err != nil {
			return err
		}
		cleaned := make([]string, 0, len(items))
		for _, item := range items {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		*s = flexibleString(strings.Join(cleaned, " "))
		return nil
	default:
		return fmt.Errorf("cannot unmarshal %v into string or string list", value.Tag)
	}
}

type flexibleTags []string

func (t *flexibleTags) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.SequenceNode:
		var items []string
		if err := value.Decode(&items); err != nil {
			return err
		}
		*t = flexibleTags(items)
		return nil
	case yaml.ScalarNode:
		var raw string
		if err := value.Decode(&raw); err != nil {
			return err
		}
		var out []string
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		*t = flexibleTags(out)
		return nil
	default:
		return fmt.Errorf("cannot unmarshal %v into tags", value.Tag)
	}
}

// UnmarshalYAML accepts both scalar strings and string arrays for allowed-tools,
// compatibility, and tags so real-world AgentSkills frontmatter parses cleanly.
func (f *Frontmatter) UnmarshalYAML(value *yaml.Node) error {
	var aux struct {
		Name          string         `yaml:"name"`
		Description   string         `yaml:"description"`
		License       string         `yaml:"license"`
		Compatibility flexibleString `yaml:"compatibility"`
		AllowedTools  flexibleString `yaml:"allowed-tools"`
		Version       string         `yaml:"version"`
		Author        string         `yaml:"author"`
		Tags          flexibleTags   `yaml:"tags"`
		Metadata      map[string]any `yaml:"metadata"`
	}
	if err := value.Decode(&aux); err != nil {
		return err
	}
	f.Name = aux.Name
	f.Description = aux.Description
	f.License = aux.License
	f.Compatibility = string(aux.Compatibility)
	f.AllowedTools = string(aux.AllowedTools)
	f.Version = aux.Version
	f.Author = aux.Author
	f.Tags = []string(aux.Tags)
	f.Metadata = aux.Metadata
	return nil
}

// ParsedSkill holds the parsed frontmatter, markdown body, and validation findings.
type ParsedSkill struct {
	FilePath       string            `json:"file_path"`
	DirName        string            `json:"dir_name"`
	Frontmatter    Frontmatter       `json:"frontmatter"`
	RawFrontmatter string            `json:"raw_frontmatter"`
	Body           string            `json:"body"`
	RawContent     string            `json:"raw_content"`
	Issues         []ValidationIssue `json:"issues"`
}

// HasErrors reports whether any validation issue has error severity.
func (p *ParsedSkill) HasErrors() bool {
	for _, issue := range p.Issues {
		if issue.Severity == SeverityError {
			return true
		}
	}
	return false
}

var (
	namePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	slugCleanRe = regexp.MustCompile(`[^a-z0-9-]+`)
	multiDashRe = regexp.MustCompile(`-{2,}`)
)

// Slugify converts an arbitrary skill name into a safe lowercase kebab-case slug.
func Slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = slugCleanRe.ReplaceAllString(s, "-")
	s = multiDashRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}

// ParseDir parses SKILL.md inside dir and runs validation checks against the directory.
func ParseDir(dir string) (*ParsedSkill, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve skill dir %s: %w", dir, err)
	}
	skillPath := filepath.Join(absDir, SkillFileName)
	data, err := os.ReadFile(skillPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ParsedSkill{
				FilePath: skillPath,
				DirName:  filepath.Base(absDir),
				Issues: []ValidationIssue{{
					Severity: SeverityError,
					Code:     "missing_skill_md",
					Message:  "SKILL.md file not found in skill directory",
				}},
			}, fmt.Errorf("read %s: %w", skillPath, err)
		}
		return nil, fmt.Errorf("read %s: %w", skillPath, err)
	}

	parsed := ParseContent(data, skillPath, filepath.Base(absDir))
	return parsed, nil
}

// ParseContent parses SKILL.md raw bytes and validates frontmatter and body.
func ParseContent(data []byte, filePath, dirName string) *ParsedSkill {
	// Strip UTF-8 BOM if present.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	raw := string(data)
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")

	result := &ParsedSkill{
		FilePath:   filePath,
		DirName:    dirName,
		RawContent: raw,
		Issues:     make([]ValidationIssue, 0),
	}

	rawFM, body, status := splitFrontmatter(normalized)
	result.RawFrontmatter = rawFM
	result.Body = strings.TrimLeft(body, "\n")

	switch status {
	case fmMissing:
		result.Issues = append(result.Issues, ValidationIssue{
			Severity: SeverityError,
			Code:     "missing_frontmatter",
			Message:  "SKILL.md must begin with YAML frontmatter delimited by '---'",
		})
		return result
	case fmUnterminated:
		result.Issues = append(result.Issues, ValidationIssue{
			Severity: SeverityError,
			Code:     "unterminated_frontmatter",
			Message:  "YAML frontmatter opening '---' has no closing delimiter",
		})
		return result
	}

	var fm Frontmatter
	if err := yaml.Unmarshal([]byte(rawFM), &fm); err != nil {
		result.Issues = append(result.Issues, ValidationIssue{
			Severity: SeverityError,
			Code:     "invalid_yaml",
			Message:  fmt.Sprintf("invalid YAML frontmatter: %v", err),
		})
		return result
	}

	var rawMap map[string]any
	if err := yaml.Unmarshal([]byte(rawFM), &rawMap); err == nil {
		fm.RawFields = rawMap
	}
	fm.Name = strings.TrimSpace(fm.Name)
	fm.Description = strings.TrimSpace(fm.Description)
	result.Frontmatter = fm

	validateFrontmatter(result)
	return result
}

type fmStatus int

const (
	fmOK fmStatus = iota
	fmMissing
	fmUnterminated
)

func splitFrontmatter(content string) (string, string, fmStatus) {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 {
		return "", "", fmMissing
	}

	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start >= len(lines) || strings.TrimSpace(lines[start]) != "---" {
		return "", content, fmMissing
	}

	end := -1
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" || trimmed == "..." {
			end = i
			break
		}
	}
	if end == -1 {
		return "", "", fmUnterminated
	}

	fm := strings.Join(lines[start+1:end], "\n")
	body := ""
	if end+1 < len(lines) {
		body = strings.Join(lines[end+1:], "\n")
	}
	return fm, body, fmOK
}

func validateFrontmatter(p *ParsedSkill) {
	fm := p.Frontmatter

	if fm.Name == "" {
		p.Issues = append(p.Issues, ValidationIssue{
			Severity: SeverityError,
			Code:     "missing_name",
			Field:    "name",
			Message:  "frontmatter field 'name' is required",
		})
	} else {
		if nameLen := utf8.RuneCountInString(fm.Name); nameLen > 64 {
			p.Issues = append(p.Issues, ValidationIssue{
				Severity: SeverityError,
				Code:     "name_too_long",
				Field:    "name",
				Message:  fmt.Sprintf("skill name %q exceeds 64 characters (%d)", fm.Name, nameLen),
			})
		}
		if strings.ContainsAny(fm.Name, `/\`) || strings.Contains(fm.Name, "..") {
			p.Issues = append(p.Issues, ValidationIssue{
				Severity: SeverityError,
				Code:     "invalid_name_path",
				Field:    "name",
				Message:  fmt.Sprintf("skill name %q must not contain path separators or traversal", fm.Name),
			})
		} else if !namePattern.MatchString(fm.Name) {
			p.Issues = append(p.Issues, ValidationIssue{
				Severity: SeverityWarning,
				Code:     "non_kebab_name",
				Field:    "name",
				Message:  fmt.Sprintf("skill name %q should use lowercase kebab-case (e.g. %q)", fm.Name, Slugify(fm.Name)),
			})
		}
		if p.DirName != "" && p.DirName != "." && p.DirName != string(filepath.Separator) && fm.Name != p.DirName {
			if Slugify(fm.Name) != Slugify(p.DirName) {
				p.Issues = append(p.Issues, ValidationIssue{
					Severity: SeverityWarning,
					Code:     "name_dir_mismatch",
					Field:    "name",
					Message:  fmt.Sprintf("frontmatter name %q differs from directory name %q", fm.Name, p.DirName),
				})
			}
		}
	}

	if fm.Description == "" {
		p.Issues = append(p.Issues, ValidationIssue{
			Severity: SeverityError,
			Code:     "missing_description",
			Field:    "description",
			Message:  "frontmatter field 'description' is required",
		})
	} else if descLen := utf8.RuneCountInString(fm.Description); descLen > 1024 {
		p.Issues = append(p.Issues, ValidationIssue{
			Severity: SeverityWarning,
			Code:     "description_too_long",
			Field:    "description",
			Message:  fmt.Sprintf("description is %d characters (recommended <= 1024)", descLen),
		})
	}

	if strings.TrimSpace(p.Body) == "" {
		p.Issues = append(p.Issues, ValidationIssue{
			Severity: SeverityWarning,
			Code:     "empty_body",
			Message:  "SKILL.md has no markdown instructions after frontmatter",
		})
	}
}

// RenderSkillMD renders a clean SKILL.md document from frontmatter and markdown body.
func RenderSkillMD(fm Frontmatter, body string) (string, error) {
	fmBytes, err := yaml.Marshal(&fm)
	if err != nil {
		return "", fmt.Errorf("marshal frontmatter: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.Write(fmBytes)
	if !strings.HasSuffix(string(fmBytes), "\n") {
		sb.WriteString("\n")
	}
	sb.WriteString("---\n\n")
	sb.WriteString(strings.TrimLeft(body, "\n"))
	if !strings.HasSuffix(body, "\n") {
		sb.WriteString("\n")
	}
	return sb.String(), nil
}
