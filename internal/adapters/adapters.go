package adapters

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/skillx/skilldeck/internal/core/store"
)

// AgentAdapter abstracts directory conventions and installation detection for an AI coding agent.
type AgentAdapter interface {
	ID() string
	DisplayName() string
	GlobalSkillDirs() []string
	ProjectSkillRelDirs() []string
	PrimaryGlobalDir() string
	PrimaryProjectRelDir() string
	DetectInstalled() bool
	IsCustom() bool
}

// AgentSummary is a JSON-serializable snapshot of an adapter's status.
type AgentSummary struct {
	ID                   string   `json:"id"`
	DisplayName          string   `json:"display_name"`
	GlobalSkillDirs      []string `json:"global_skill_dirs"`
	ProjectSkillRelDirs  []string `json:"project_skill_rel_dirs"`
	PrimaryGlobalDir     string   `json:"primary_global_dir"`
	PrimaryProjectRelDir string   `json:"primary_project_rel_dir"`
	Installed            bool     `json:"installed"`
	Custom               bool     `json:"custom"`
}

// LookupPathFunc abstracts exec.LookPath for deterministic testing.
type LookupPathFunc func(file string) (string, error)

type presetAdapter struct {
	id                  string
	displayName         string
	globalSkillDirs     []string
	projectSkillRelDirs []string
	detectDirs          []string
	detectBinaries      []string
	lookupPath          LookupPathFunc
	custom              bool
}

func (a *presetAdapter) ID() string                    { return a.id }
func (a *presetAdapter) DisplayName() string           { return a.displayName }
func (a *presetAdapter) GlobalSkillDirs() []string     { return append([]string(nil), a.globalSkillDirs...) }
func (a *presetAdapter) ProjectSkillRelDirs() []string { return append([]string(nil), a.projectSkillRelDirs...) }
func (a *presetAdapter) IsCustom() bool                { return a.custom }

func (a *presetAdapter) PrimaryGlobalDir() string {
	if len(a.globalSkillDirs) == 0 {
		return ""
	}
	return a.globalSkillDirs[0]
}

func (a *presetAdapter) PrimaryProjectRelDir() string {
	if len(a.projectSkillRelDirs) == 0 {
		return ""
	}
	return a.projectSkillRelDirs[0]
}

func (a *presetAdapter) DetectInstalled() bool {
	for _, dir := range a.detectDirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return true
		}
	}
	for _, dir := range a.globalSkillDirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return true
		}
	}
	if a.lookupPath != nil {
		for _, bin := range a.detectBinaries {
			if _, err := a.lookupPath(bin); err == nil {
				return true
			}
		}
	}
	return false
}

// RegistryOption customizes adapter registry initialization.
type RegistryOption func(*registryConfig)

type registryConfig struct {
	lookupPath LookupPathFunc
}

// WithLookupPath overrides binary lookup used in DetectInstalled (pass nil in tests to isolate from host PATH).
func WithLookupPath(fn LookupPathFunc) RegistryOption {
	return func(c *registryConfig) {
		c.lookupPath = fn
	}
}

// Registry holds built-in and user-configured agent adapters.
type Registry struct {
	userHome string
	order    []string
	adapters map[string]AgentAdapter
}

// NewRegistry creates a Registry with all built-in presets plus custom agent definitions.
func NewRegistry(userHome string, custom []store.CustomAgentConfig, opts ...RegistryOption) *Registry {
	if userHome == "" {
		if h, err := os.UserHomeDir(); err == nil {
			userHome = h
		}
	}
	cfg := registryConfig{lookupPath: exec.LookPath}
	for _, opt := range opts {
		opt(&cfg)
	}

	r := &Registry{
		userHome: userHome,
		adapters: make(map[string]AgentAdapter),
	}

	builtins := []*presetAdapter{
		{
			id:                  "claude-code",
			displayName:         "Claude Code",
			globalSkillDirs:     []string{filepath.Join(userHome, ".claude", "skills")},
			projectSkillRelDirs: []string{filepath.Join(".claude", "skills")},
			detectDirs:          []string{filepath.Join(userHome, ".claude")},
			detectBinaries:      []string{"claude"},
			lookupPath:          cfg.lookupPath,
		},
		{
			id:                  "cursor",
			displayName:         "Cursor",
			globalSkillDirs:     []string{filepath.Join(userHome, ".cursor", "skills")},
			projectSkillRelDirs: []string{filepath.Join(".cursor", "skills")},
			detectDirs:          []string{filepath.Join(userHome, ".cursor")},
			detectBinaries:      []string{"cursor"},
			lookupPath:          cfg.lookupPath,
		},
		{
			id:                  "codex",
			displayName:         "Codex",
			globalSkillDirs:     []string{filepath.Join(userHome, ".codex", "skills")},
			projectSkillRelDirs: []string{filepath.Join(".codex", "skills")},
			detectDirs:          []string{filepath.Join(userHome, ".codex")},
			detectBinaries:      []string{"codex"},
			lookupPath:          cfg.lookupPath,
		},
		{
			id:                  "gemini-cli",
			displayName:         "Gemini CLI",
			globalSkillDirs:     []string{filepath.Join(userHome, ".gemini", "skills")},
			projectSkillRelDirs: []string{filepath.Join(".gemini", "skills")},
			detectDirs:          []string{filepath.Join(userHome, ".gemini")},
			detectBinaries:      []string{"gemini"},
			lookupPath:          cfg.lookupPath,
		},
		{
			id:                  "opencode",
			displayName:         "OpenCode",
			globalSkillDirs:     []string{filepath.Join(userHome, ".config", "opencode", "skills")},
			projectSkillRelDirs: []string{filepath.Join(".opencode", "skills")},
			detectDirs:          []string{filepath.Join(userHome, ".config", "opencode")},
			detectBinaries:      []string{"opencode"},
			lookupPath:          cfg.lookupPath,
		},
		{
			id:                  "copilot",
			displayName:         "GitHub Copilot / Generic",
			globalSkillDirs:     []string{filepath.Join(userHome, ".agents", "skills")},
			projectSkillRelDirs: []string{filepath.Join(".github", "skills"), filepath.Join(".agents", "skills")},
			detectDirs:          []string{filepath.Join(userHome, ".agents"), filepath.Join(userHome, ".copilot")},
			lookupPath:          cfg.lookupPath,
		},
	}

	for _, b := range builtins {
		r.register(b)
	}

	for _, c := range custom {
		id := strings.TrimSpace(c.ID)
		if id == "" {
			continue
		}
		display := strings.TrimSpace(c.DisplayName)
		if display == "" {
			display = id
		}
		globals := make([]string, 0, len(c.GlobalDirs))
		for _, g := range c.GlobalDirs {
			if strings.TrimSpace(g) != "" {
				globals = append(globals, expandPath(g, userHome))
			}
		}
		proj := make([]string, 0, len(c.ProjectRelDirs))
		for _, p := range c.ProjectRelDirs {
			if strings.TrimSpace(p) != "" {
				proj = append(proj, filepath.Clean(p))
			}
		}
		r.register(&presetAdapter{
			id:                  id,
			displayName:         display,
			globalSkillDirs:     globals,
			projectSkillRelDirs: proj,
			detectDirs:          globals,
			custom:              true,
		})
	}

	return r
}

func (r *Registry) register(a AgentAdapter) {
	if _, exists := r.adapters[a.ID()]; !exists {
		r.order = append(r.order, a.ID())
	}
	r.adapters[a.ID()] = a
}

// All returns all registered adapters in deterministic order.
func (r *Registry) All() []AgentAdapter {
	res := make([]AgentAdapter, 0, len(r.order))
	for _, id := range r.order {
		res = append(res, r.adapters[id])
	}
	return res
}

// Get returns the adapter matching id (case-insensitive) and common aliases.
func (r *Registry) Get(id string) (AgentAdapter, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	aliases := map[string]string{
		"claude":  "claude-code",
		"gemini":  "gemini-cli",
		"github":  "copilot",
		"generic": "copilot",
		"agents":  "copilot",
	}
	if mapped, ok := aliases[key]; ok {
		key = mapped
	}
	a, ok := r.adapters[key]
	return a, ok
}

// Detected returns all adapters whose host environment appears installed.
func (r *Registry) Detected() []AgentAdapter {
	var res []AgentAdapter
	for _, a := range r.All() {
		if a.DetectInstalled() {
			res = append(res, a)
		}
	}
	return res
}

// Summaries returns serializable summaries for all registered adapters.
func (r *Registry) Summaries() []AgentSummary {
	all := r.All()
	res := make([]AgentSummary, 0, len(all))
	for _, a := range all {
		res = append(res, Summarize(a))
	}
	return res
}

// Summarize builds an AgentSummary from an AgentAdapter.
func Summarize(a AgentAdapter) AgentSummary {
	return AgentSummary{
		ID:                   a.ID(),
		DisplayName:          a.DisplayName(),
		GlobalSkillDirs:      a.GlobalSkillDirs(),
		ProjectSkillRelDirs:  a.ProjectSkillRelDirs(),
		PrimaryGlobalDir:     a.PrimaryGlobalDir(),
		PrimaryProjectRelDir: a.PrimaryProjectRelDir(),
		Installed:            a.DetectInstalled(),
		Custom:               a.IsCustom(),
	}
}

// AllProjectRelDirs returns a deduplicated sorted list of project-relative skill dirs across adapters.
func (r *Registry) AllProjectRelDirs() []string {
	seen := make(map[string]struct{})
	for _, a := range r.All() {
		for _, rel := range a.ProjectSkillRelDirs() {
			seen[filepath.Clean(rel)] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for rel := range seen {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

// MatchAgentForDir resolves which adapter owns parentDir (global or workspace relative), if any.
func (r *Registry) MatchAgentForDir(parentDir string) (agentID string, scope string) {
	cleanParent := filepath.Clean(parentDir)
	for _, a := range r.All() {
		for _, gd := range a.GlobalSkillDirs() {
			if filepath.Clean(gd) == cleanParent {
				return a.ID(), "global"
			}
		}
	}
	slashParent := filepath.ToSlash(cleanParent)
	for _, a := range r.All() {
		for _, rel := range a.ProjectSkillRelDirs() {
			suffix := "/" + filepath.ToSlash(filepath.Clean(rel))
			if strings.HasSuffix(slashParent, suffix) {
				return a.ID(), "workspace"
			}
		}
	}
	return "", ""
}

func expandPath(p, userHome string) string {
	if !strings.HasPrefix(p, "~") {
		return filepath.Clean(p)
	}
	if p == "~" {
		return userHome
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(userHome, p[2:])
	}
	return filepath.Clean(p)
}
