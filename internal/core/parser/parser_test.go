package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseContent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		dirName      string
		content      string
		wantName     string
		wantDesc     string
		wantErr      bool
		wantCode     string
		wantIssues   int
	}{
		{
			name:    "valid frontmatter and body",
			dirName: "code-review",
			content: "---\nname: code-review\ndescription: Structured code review workflow.\nlicense: MIT\ntags:\n  - review\n  - quality\n---\n\n# Code Review\nCheck invariants.\n",
			wantName: "code-review",
			wantDesc: "Structured code review workflow.",
			wantErr:  false,
		},
		{
			name:     "valid with UTF-8 BOM and CRLF",
			dirName:  "win-skill",
			content:  "\xef\xbb\xbf---\r\nname: win-skill\r\ndescription: Works on Windows.\r\n---\r\n\r\n# Body\r\n",
			wantName: "win-skill",
			wantDesc: "Works on Windows.",
			wantErr:  false,
		},
		{
			name:     "missing frontmatter",
			dirName:  "no-fm",
			content:  "# Just markdown\nNo YAML block here.\n",
			wantErr:  true,
			wantCode: "missing_frontmatter",
		},
		{
			name:     "unterminated frontmatter",
			dirName:  "bad-fm",
			content:  "---\nname: bad-fm\ndescription: Missing close\n",
			wantErr:  true,
			wantCode: "unterminated_frontmatter",
		},
		{
			name:     "invalid YAML",
			dirName:  "broken-yaml",
			content:  "---\nname: [unclosed\n---\nBody\n",
			wantErr:  true,
			wantCode: "invalid_yaml",
		},
		{
			name:     "missing required name and description",
			dirName:  "incomplete",
			content:  "---\nlicense: MIT\n---\nBody\n",
			wantErr:  true,
			wantCode: "missing_name",
		},
		{
			name:     "path traversal in name rejected",
			dirName:  "evil",
			content:  "---\nname: ../escape\ndescription: Bad name\n---\nBody\n",
			wantErr:  true,
			wantCode: "invalid_name_path",
		},
		{
			name:     "non-kebab name and dir mismatch emit warnings",
			dirName:  "other-dir",
			content:  "---\nname: My Skill\ndescription: Valid desc\n---\nBody\n",
			wantName: "My Skill",
			wantDesc: "Valid desc",
			wantErr:  false,
			wantCode: "non_kebab_name",
		},
		{
			name:     "allowed-tools as YAML sequence and inline metadata object",
			dirName:  "discord",
			content:  "---\nname: discord\ndescription: \"Discord messaging workflows.\"\nmetadata: { \"openclaw\": { \"emoji\": \"🎮\" } }\nallowed-tools: [\"message\", \"read\"]\n---\n\n# Discord\nBody.\n",
			wantName: "discord",
			wantDesc: "Discord messaging workflows.",
			wantErr:  false,
		},
		{
			name:     "multi-byte CJK description counted by runes not bytes",
			dirName:  "cjk-skill",
			content:  "---\nname: cjk-skill\ndescription: " + strings.Repeat("中文描述", 100) + "\n---\n\n# Body\n",
			wantName: "cjk-skill",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ParseContent([]byte(tt.content), "/tmp/"+tt.dirName+"/SKILL.md", tt.dirName)
			if got.HasErrors() != tt.wantErr {
				t.Fatalf("HasErrors() = %v, want %v (issues: %+v)", got.HasErrors(), tt.wantErr, got.Issues)
			}
			if tt.name == "allowed-tools as YAML sequence and inline metadata object" {
				if got.Frontmatter.AllowedTools != "message read" {
					t.Errorf("AllowedTools = %q, want %q", got.Frontmatter.AllowedTools, "message read")
				}
				if len(got.Issues) != 0 {
					t.Errorf("unexpected issues: %+v", got.Issues)
				}
			}
			if tt.name == "multi-byte CJK description counted by runes not bytes" && len(got.Issues) != 0 {
				t.Errorf("expected zero issues for 400-rune CJK description (1200 UTF-8 bytes), got: %+v", got.Issues)
			}
			if tt.wantName != "" && got.Frontmatter.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", got.Frontmatter.Name, tt.wantName)
			}
			if tt.wantDesc != "" && got.Frontmatter.Description != tt.wantDesc {
				t.Errorf("Description = %q, want %q", got.Frontmatter.Description, tt.wantDesc)
			}
			if tt.wantCode != "" {
				found := false
				for _, iss := range got.Issues {
					if iss.Code == tt.wantCode {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected issue code %q in %+v", tt.wantCode, got.Issues)
				}
			}
		})
	}
}

func TestParseDirAndRenderRoundTrip(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "my-skill")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	fm := Frontmatter{
		Name:        "my-skill",
		Description: "Round-trip rendered skill.",
		License:     "Apache-2.0",
		Tags:        []string{"go", "testing"},
	}
	rendered, err := RenderSkillMD(fm, "# My Skill\n\nFollow these steps.")
	if err != nil {
		t.Fatalf("RenderSkillMD failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, SkillFileName), []byte(rendered), 0o644); err != nil {
		t.Fatal(err)
	}

	parsed, err := ParseDir(dir)
	if err != nil {
		t.Fatalf("ParseDir failed: %v", err)
	}
	if parsed.HasErrors() {
		t.Fatalf("unexpected validation errors: %+v", parsed.Issues)
	}
	if parsed.Frontmatter.Name != fm.Name || parsed.Frontmatter.Description != fm.Description {
		t.Errorf("round-trip mismatch: got %+v", parsed.Frontmatter)
	}
	if !strings.Contains(parsed.Body, "Follow these steps.") {
		t.Errorf("unexpected body: %q", parsed.Body)
	}
}

func TestSlugify(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"Code Review":      "code-review",
		"my_cool__skill!!": "my-cool-skill",
		"  PDF---Helper  ": "pdf-helper",
		"Already-Valid-2":  "already-valid-2",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
