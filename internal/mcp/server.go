package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/skillx/skilldeck/internal/core"
	"github.com/skillx/skilldeck/internal/core/discovery"
	"github.com/skillx/skilldeck/internal/core/doctor"
	"github.com/skillx/skilldeck/internal/core/parser"
	"github.com/skillx/skilldeck/internal/core/store"
)

// ServerVersion is advertised during MCP initialization.
const ServerVersion = "0.1.0"

// New builds an MCP server backed by core.Manager with all SkillX tools registered.
func New(mgr *core.Manager) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:        "skilldeck",
		Title:       "SkillX / SkillDeck Agent Skill Manager",
		Description: "Deterministic Agent Skill Manager for discovering, installing, projecting, validating, scaffolding, and repairing skills across AI coding agents.",
		Version:     ServerVersion,
	}, &mcp.ServerOptions{
		Instructions: "Use these tools to manage agent skills via SkillX (~/.skilldeck). Never manually create symlinks or edit agent skill folders directly.",
	})

	registerListSkills(server, mgr)
	registerSearchSkills(server, mgr)
	registerInspectSkill(server, mgr)
	registerEnableSkill(server, mgr)
	registerDisableSkill(server, mgr)
	registerInstallSkill(server, mgr)
	registerAdoptSkill(server, mgr)
	registerValidateSkill(server, mgr)
	registerScaffoldSkill(server, mgr)
	registerRunDoctor(server, mgr)

	return server
}

// RunStdio runs the MCP server over standard input/output until ctx is cancelled or EOF.
func RunStdio(ctx context.Context, mgr *core.Manager) error {
	return New(mgr).Run(ctx, &mcp.StdioTransport{})
}

func boolPtr(b bool) *bool { return &b }

// --- Compact response DTOs optimized for LLM context efficiency ---

type compactProjection struct {
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	AgentID    string `json:"agent_id,omitempty"`
	Mode       string `json:"mode"`
	Status     string `json:"status"`
	TargetPath string `json:"target_path"`
}

type compactSkill struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	SourceType  string              `json:"source_type"`
	SkillDir    string              `json:"skill_dir"`
	Tags        []string            `json:"tags,omitempty"`
	Healthy     bool                `json:"healthy"`
	Projections []compactProjection `json:"projections"`
}

func toCompactSkill(sv core.SkillView) compactSkill {
	projs := make([]compactProjection, 0, len(sv.Projections))
	for _, p := range sv.Projections {
		projs = append(projs, compactProjection{
			TargetType: string(p.TargetType),
			TargetID:   p.TargetID,
			AgentID:    p.AgentID,
			Mode:       string(p.Mode),
			Status:     string(p.Status),
			TargetPath: p.TargetPath,
		})
	}
	return compactSkill{
		ID:          sv.ID,
		Name:        sv.Name,
		Description: sv.Description,
		SourceType:  string(sv.SourceType),
		SkillDir:    sv.SkillDir,
		Tags:        sv.Tags,
		Healthy:     sv.Healthy,
		Projections: projs,
	}
}

// 1. list_skills
type listSkillsInput struct {
	AgentID    string `json:"agent_id,omitempty" jsonschema:"Filter by agent ID (e.g. claude-code, cursor, codex, gemini-cli, opencode, copilot)"`
	Workspace  string `json:"workspace,omitempty" jsonschema:"Filter by registered workspace directory path"`
	SourceType string `json:"source_type,omitempty" jsonschema:"Filter by source type: git, local-adopted, local-tracked, or scaffolded"`
}

type listSkillsOutput struct {
	Count  int            `json:"count"`
	Skills []compactSkill `json:"skills"`
}

func registerListSkills(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_skills",
		Title:       "List Managed Skills",
		Description: "List all skills managed in the SkillDeck manifest, optionally filtered by target agent, workspace path, or source type.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listSkillsInput) (*mcp.CallToolResult, listSkillsOutput, error) {
		skills, err := mgr.ListSkills(core.ListFilter{
			AgentID:    in.AgentID,
			Workspace:  in.Workspace,
			SourceType: store.SourceType(in.SourceType),
		})
		if err != nil {
			return nil, listSkillsOutput{}, err
		}
		out := make([]compactSkill, 0, len(skills))
		for _, sv := range skills {
			out = append(out, toCompactSkill(sv))
		}
		return nil, listSkillsOutput{Count: len(out), Skills: out}, nil
	})
}

// 2. search_skills
type searchSkillsInput struct {
	Query string `json:"query" jsonschema:"Search query matched across skill ID, name, description, tags, and SKILL.md body"`
}

type searchSkillsOutput struct {
	Query  string         `json:"query"`
	Count  int            `json:"count"`
	Skills []compactSkill `json:"skills"`
}

func registerSearchSkills(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_skills",
		Title:       "Search Managed Skills",
		Description: "Search managed skills by keyword across name, description, tags, and instructions, ranked by relevance.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in searchSkillsInput) (*mcp.CallToolResult, searchSkillsOutput, error) {
		skills, err := mgr.SearchSkills(in.Query)
		if err != nil {
			return nil, searchSkillsOutput{}, err
		}
		out := make([]compactSkill, 0, len(skills))
		for _, sv := range skills {
			out = append(out, toCompactSkill(sv))
		}
		return nil, searchSkillsOutput{Query: in.Query, Count: len(out), Skills: out}, nil
	})
}

// 3. inspect_skill
type inspectSkillInput struct {
	SkillID     string `json:"skill_id" jsonschema:"Managed skill ID to inspect"`
	IncludeBody bool   `json:"include_body,omitempty" jsonschema:"Include full SKILL.md markdown body (default false to keep output compact)"`
	FilePath    string `json:"file_path,omitempty" jsonschema:"Optional relative path of a bundled file inside the skill to preview"`
}

type compactFileEntry struct {
	RelPath string `json:"rel_path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size,omitempty"`
}

func flattenFileTree(nodes []core.FileNode) []compactFileEntry {
	var out []compactFileEntry
	var walk func(items []core.FileNode)
	walk = func(items []core.FileNode) {
		for _, n := range items {
			out = append(out, compactFileEntry{
				RelPath: n.RelPath,
				IsDir:   n.IsDir,
				Size:    n.Size,
			})
			if len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	walk(nodes)
	if out == nil {
		return []compactFileEntry{}
	}
	return out
}

type inspectSkillOutput struct {
	Skill       compactSkill             `json:"skill"`
	Frontmatter parser.Frontmatter       `json:"frontmatter"`
	Body        string                   `json:"body,omitempty"`
	Files       []compactFileEntry       `json:"files"`
	Issues      []parser.ValidationIssue `json:"issues"`
	FilePreview *core.SkillFileContent   `json:"file_preview,omitempty"`
}

func registerInspectSkill(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "inspect_skill",
		Title:       "Inspect Skill",
		Description: "Return detailed metadata, projections, validation issues, bundled file tree, and optional SKILL.md body or bundled file preview for a managed skill.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in inspectSkillInput) (*mcp.CallToolResult, inspectSkillOutput, error) {
		if strings.TrimSpace(in.SkillID) == "" {
			return nil, inspectSkillOutput{}, errors.New("skill_id is required")
		}
		detail, err := mgr.InspectSkill(in.SkillID)
		if err != nil {
			return nil, inspectSkillOutput{}, err
		}
		out := inspectSkillOutput{
			Skill:       toCompactSkill(detail.SkillView),
			Frontmatter: detail.Frontmatter,
			Files:       flattenFileTree(detail.Files),
			Issues:      detail.Issues,
		}
		if in.IncludeBody {
			out.Body = detail.Body
		}
		if strings.TrimSpace(in.FilePath) != "" {
			fc, err := mgr.ReadSkillFile(in.SkillID, in.FilePath)
			if err != nil {
				return nil, inspectSkillOutput{}, err
			}
			out.FilePreview = fc
		}
		return nil, out, nil
	})
}

// 4. enable_skill
type enableSkillInput struct {
	SkillID    string `json:"skill_id" jsonschema:"Managed skill ID to project/enable"`
	Target     string `json:"target" jsonschema:"Target agent ID (claude-code, cursor, codex, gemini-cli, opencode, copilot) or absolute workspace directory path"`
	AgentID    string `json:"agent_id,omitempty" jsonschema:"Optional agent adapter ID when target is a workspace path (defaults to claude-code)"`
	PreferCopy bool   `json:"prefer_copy,omitempty" jsonschema:"Force copy mode instead of symlink/junction"`
}

type enableSkillOutput struct {
	SkillID    string            `json:"skill_id"`
	Projection compactProjection `json:"projection"`
}

func registerEnableSkill(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "enable_skill",
		Title:       "Enable Skill on Target",
		Description: "Project a managed skill into an agent's global skills directory or a project workspace using a safe cross-platform link (symlink on Unix, NTFS junction on Windows, or copy fallback).",
		Annotations: &mcp.ToolAnnotations{
			IdempotentHint:  true,
			DestructiveHint: boolPtr(false),
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in enableSkillInput) (*mcp.CallToolResult, enableSkillOutput, error) {
		proj, err := mgr.LinkSkill(core.LinkRequest{
			SkillID:    in.SkillID,
			Target:     in.Target,
			AgentID:    in.AgentID,
			PreferCopy: in.PreferCopy,
		})
		if err != nil {
			return nil, enableSkillOutput{}, err
		}
		return nil, enableSkillOutput{
			SkillID: in.SkillID,
			Projection: compactProjection{
				TargetType: string(proj.TargetType),
				TargetID:   proj.TargetID,
				AgentID:    proj.AgentID,
				Mode:       string(proj.Mode),
				Status:     string(proj.Status),
				TargetPath: proj.TargetPath,
			},
		}, nil
	})
}

// 5. disable_skill
type disableSkillInput struct {
	SkillID string `json:"skill_id" jsonschema:"Managed skill ID to unlink/disable"`
	Target  string `json:"target" jsonschema:"Target agent ID or workspace path to disable the skill on"`
	AgentID string `json:"agent_id,omitempty" jsonschema:"Optional agent adapter ID when target is a workspace path"`
}

type disableSkillOutput struct {
	SkillID  string `json:"skill_id"`
	Target   string `json:"target"`
	Disabled bool   `json:"disabled"`
}

func registerDisableSkill(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "disable_skill",
		Title:       "Disable Skill on Target",
		Description: "Safely remove a skill projection from an agent or workspace without deleting the canonical skill or touching unmanaged directories.",
		Annotations: &mcp.ToolAnnotations{
			IdempotentHint:  true,
			DestructiveHint: boolPtr(false),
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in disableSkillInput) (*mcp.CallToolResult, disableSkillOutput, error) {
		if err := mgr.UnlinkSkill(core.UnlinkRequest{
			SkillID: in.SkillID,
			Target:  in.Target,
			AgentID: in.AgentID,
		}); err != nil {
			return nil, disableSkillOutput{}, err
		}
		return nil, disableSkillOutput{
			SkillID:  in.SkillID,
			Target:   in.Target,
			Disabled: true,
		}, nil
	})
}

// 6. install_skill
type installSkillInput struct {
	Source      string   `json:"source" jsonschema:"GitHub repo URL, subdirectory tree URL, owner/repo shorthand, git URL, or local directory path"`
	SelectedIDs []string `json:"selected_ids,omitempty" jsonschema:"Optional list of skill IDs to install from a multi-skill repository (empty installs all)"`
	Targets     []string `json:"targets,omitempty" jsonschema:"Optional list of agent IDs or workspace paths to enable immediately after install"`
	Overwrite   bool     `json:"overwrite,omitempty" jsonschema:"Replace existing canonical skill if already installed"`
}

type installSkillOutput struct {
	Method    string         `json:"method"`
	Count     int            `json:"count"`
	Installed []compactSkill `json:"installed"`
}

func registerInstallSkill(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "install_skill",
		Title:       "Install Skill",
		Description: "Fetch and install one or more skills from a GitHub URL, subdirectory URL, git repo, or local directory into the canonical store and optionally enable them on target agents.",
		Annotations: &mcp.ToolAnnotations{
			DestructiveHint: boolPtr(false),
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in installSkillInput) (*mcp.CallToolResult, installSkillOutput, error) {
		res, err := mgr.Add(ctx, core.AddRequest{
			Source:      in.Source,
			SelectedIDs: in.SelectedIDs,
			Targets:     in.Targets,
			Overwrite:   in.Overwrite,
		})
		if err != nil {
			return nil, installSkillOutput{}, err
		}
		out := make([]compactSkill, 0, len(res.Installed))
		for _, sv := range res.Installed {
			out = append(out, toCompactSkill(sv))
		}
		return nil, installSkillOutput{
			Method:    res.Method,
			Count:     len(out),
			Installed: out,
		}, nil
	})
}

// 7. adopt_skill
type adoptSkillInput struct {
	Path        string `json:"path" jsonschema:"Absolute or relative path to an unmanaged skill directory"`
	Mode        string `json:"mode,omitempty" jsonschema:"Ingestion mode: 'adopt' (default: move into canonical store and link back) or 'track' (index in-place without moving files)"`
	SkillID     string `json:"skill_id,omitempty" jsonschema:"Optional custom canonical skill ID"`
	AllowRename bool   `json:"allow_rename,omitempty" jsonschema:"Automatically suffix skill ID if another skill already uses that ID"`
}

type adoptSkillOutput struct {
	Mode  string       `json:"mode"`
	Skill compactSkill `json:"skill"`
}

func registerAdoptSkill(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "adopt_skill",
		Title:       "Adopt or Track Unmanaged Skill",
		Description: "Bring an unmanaged scattered skill under SkillDeck management, either by adopting it into the canonical store with a replacement link ('adopt') or tracking it in-place ('track').",
		Annotations: &mcp.ToolAnnotations{
			DestructiveHint: boolPtr(false),
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in adoptSkillInput) (*mcp.CallToolResult, adoptSkillOutput, error) {
		mode := strings.ToLower(strings.TrimSpace(in.Mode))
		if mode == "" {
			mode = "adopt"
		}
		switch mode {
		case "adopt":
			sv, err := mgr.Adopt(in.Path, discovery.AdoptOptions{
				SkillID:     in.SkillID,
				AllowRename: in.AllowRename,
			})
			if err != nil {
				return nil, adoptSkillOutput{}, err
			}
			return nil, adoptSkillOutput{Mode: "adopt", Skill: toCompactSkill(*sv)}, nil
		case "track":
			sv, err := mgr.Track(in.Path, discovery.TrackOptions{
				SkillID:     in.SkillID,
				AllowRename: in.AllowRename,
			})
			if err != nil {
				return nil, adoptSkillOutput{}, err
			}
			return nil, adoptSkillOutput{Mode: "track", Skill: toCompactSkill(*sv)}, nil
		default:
			return nil, adoptSkillOutput{}, fmt.Errorf("invalid mode %q: expected 'adopt' or 'track'", in.Mode)
		}
	})
}

// 8. validate_skill
type validateSkillInput struct {
	Target string `json:"target" jsonschema:"Managed skill ID or filesystem path to a skill directory / SKILL.md"`
}

type validateSkillOutput struct {
	Valid       bool                     `json:"valid"`
	FilePath    string                   `json:"file_path"`
	Frontmatter parser.Frontmatter       `json:"frontmatter"`
	Issues      []parser.ValidationIssue `json:"issues"`
}

func registerValidateSkill(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "validate_skill",
		Title:       "Validate SKILL.md",
		Description: "Parse and validate SKILL.md YAML frontmatter and directory conventions for a managed skill ID or local directory path.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in validateSkillInput) (*mcp.CallToolResult, validateSkillOutput, error) {
		parsed, err := mgr.ValidateSkill(in.Target)
		if err != nil && parsed == nil {
			return nil, validateSkillOutput{}, err
		}
		return nil, validateSkillOutput{
			Valid:       !parsed.HasErrors(),
			FilePath:    parsed.FilePath,
			Frontmatter: parsed.Frontmatter,
			Issues:      parsed.Issues,
		}, nil
	})
}

// 9. scaffold_skill
type scaffoldSkillInput struct {
	Name        string   `json:"name" jsonschema:"Name of the new skill (converted to lowercase kebab-case ID)"`
	Description string   `json:"description" jsonschema:"Concise description of when an agent should trigger and use this skill"`
	License     string   `json:"license,omitempty" jsonschema:"Optional license identifier (e.g. MIT)"`
	Author      string   `json:"author,omitempty" jsonschema:"Optional author name"`
	Tags        []string `json:"tags,omitempty" jsonschema:"Optional search tags"`
	Targets     []string `json:"targets,omitempty" jsonschema:"Optional target agent IDs or workspace paths to link immediately"`
	OutputDir   string   `json:"output_dir,omitempty" jsonschema:"Optional directory where the skill is scaffolded and tracked in-place instead of canonical store"`
}

type scaffoldSkillOutput struct {
	Skill compactSkill `json:"skill"`
}

func registerScaffoldSkill(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "scaffold_skill",
		Title:       "Scaffold New Skill",
		Description: "Create a new, validated SKILL.md template in the canonical store (or a project directory tracked in-place) and optionally enable it on target agents.",
		Annotations: &mcp.ToolAnnotations{
			DestructiveHint: boolPtr(false),
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in scaffoldSkillInput) (*mcp.CallToolResult, scaffoldSkillOutput, error) {
		sv, err := mgr.ScaffoldSkill(core.ScaffoldRequest{
			Name:        in.Name,
			Description: in.Description,
			License:     in.License,
			Author:      in.Author,
			Tags:        in.Tags,
			Targets:     in.Targets,
			OutputDir:   in.OutputDir,
		})
		if err != nil {
			return nil, scaffoldSkillOutput{}, err
		}
		return nil, scaffoldSkillOutput{Skill: toCompactSkill(*sv)}, nil
	})
}

// 10. run_doctor
type runDoctorInput struct {
	Fix     bool   `json:"fix,omitempty" jsonschema:"When true, safely auto-repair fixable broken/missing links, copy drift, and stale hashes without deleting unmanaged directories"`
	IssueID string `json:"issue_id,omitempty" jsonschema:"Optional specific issue ID to repair when fix=true"`
}

func registerRunDoctor(s *mcp.Server, mgr *core.Manager) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "run_doctor",
		Title:       "Run SkillDeck Doctor",
		Description: "Audit managed skills, projection links, copy drift, name collisions, frontmatter validity, and scattered unmanaged skills. Pass fix=true for safe auto-repair.",
		Annotations: &mcp.ToolAnnotations{
			IdempotentHint:  true,
			DestructiveHint: boolPtr(false),
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in runDoctorInput) (*mcp.CallToolResult, *doctor.Report, error) {
		if in.Fix {
			rep, err := mgr.DoctorFix(in.IssueID)
			return nil, rep, err
		}
		rep, err := mgr.DoctorCheck()
		return nil, rep, err
	})
}
