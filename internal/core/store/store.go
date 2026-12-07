package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/parser"
)

const (
	// EnvHome overrides the default ~/.skilldeck location (essential for isolated tests).
	EnvHome = "SKILLDECK_HOME"
	// CurrentSchemaVersion is the current manifest.toml schema version.
	CurrentSchemaVersion = 1
	// ManifestFileName is the canonical state filename.
	ManifestFileName = "manifest.toml"
	// StoreDirName holds canonical skill directories.
	StoreDirName = "store"
)

// SourceType identifies how a managed skill entered the system.
type SourceType string

const (
	SourceGit          SourceType = "git"
	SourceLocalAdopted SourceType = "local-adopted"
	SourceLocalTracked SourceType = "local-tracked"
	SourceScaffolded   SourceType = "scaffolded"
)

// TargetType distinguishes global agent projections from workspace projections.
type TargetType string

const (
	TargetTypeAgent     TargetType = "agent"
	TargetTypeWorkspace TargetType = "workspace"
)

// ErrSkillNotFound is returned when a skill ID cannot be found in manifest.toml.
var ErrSkillNotFound = errors.New("skill not found")

// ErrSkillExists is returned when inserting a skill whose ID already exists.
var ErrSkillExists = errors.New("skill already exists")

// Manifest is the declarative Single Source of Truth persisted in ~/.skilldeck/manifest.toml.
type Manifest struct {
	SchemaVersion int                 `toml:"schema_version" json:"schema_version"`
	Settings      Settings            `toml:"settings" json:"settings"`
	CustomAgents  []CustomAgentConfig `toml:"custom_agents,omitempty" json:"custom_agents"`
	Workspaces    []WorkspaceRecord   `toml:"workspaces,omitempty" json:"workspaces"`
	Skills        []SkillRecord       `toml:"skills,omitempty" json:"skills"`
}

// Settings stores global SkillDeck configuration options.
type Settings struct {
	DefaultLinkMode linker.Mode `toml:"default_link_mode,omitempty" json:"default_link_mode"`
	CustomScanPaths []string    `toml:"custom_scan_paths,omitempty" json:"custom_scan_paths"`
}

// CustomAgentConfig defines a user-configured custom agent adapter.
type CustomAgentConfig struct {
	ID             string   `toml:"id" json:"id"`
	DisplayName    string   `toml:"display_name" json:"display_name"`
	GlobalDirs     []string `toml:"global_dirs" json:"global_dirs"`
	ProjectRelDirs []string `toml:"project_rel_dirs,omitempty" json:"project_rel_dirs"`
}

// WorkspaceRecord tracks a registered project workspace root.
type WorkspaceRecord struct {
	Path    string    `toml:"path" json:"path"`
	Name    string    `toml:"name" json:"name"`
	AddedAt time.Time `toml:"added_at" json:"added_at"`
}

// SkillRecord represents a managed skill entry in manifest.toml.
type SkillRecord struct {
	ID            string       `toml:"id" json:"id"`
	Name          string       `toml:"name" json:"name"`
	Description   string       `toml:"description,omitempty" json:"description,omitempty"`
	SourceType    SourceType   `toml:"source_type" json:"source_type"`
	SourceURL     string       `toml:"source_url,omitempty" json:"source_url,omitempty"`
	SourceSubpath string       `toml:"source_subpath,omitempty" json:"source_subpath,omitempty"`
	SourceRef     string       `toml:"source_ref,omitempty" json:"source_ref,omitempty"`
	OriginalPath  string       `toml:"original_path,omitempty" json:"original_path,omitempty"`
	StorePath     string       `toml:"store_path,omitempty" json:"store_path,omitempty"`
	ContentHash   string       `toml:"content_hash" json:"content_hash"`
	InstalledAt   time.Time    `toml:"installed_at" json:"installed_at"`
	UpdatedAt     time.Time    `toml:"updated_at" json:"updated_at"`
	Projections   []Projection `toml:"projections,omitempty" json:"projections"`
}

// Projection represents a single link/copy deployment of a skill to an agent or workspace.
type Projection struct {
	TargetType  TargetType  `toml:"target_type" json:"target_type"`
	TargetID    string      `toml:"target_id" json:"target_id"`
	AgentID     string      `toml:"agent_id,omitempty" json:"agent_id,omitempty"`
	Mode        linker.Mode `toml:"mode" json:"mode"`
	TargetPath  string      `toml:"target_path" json:"target_path"`
	ContentHash string      `toml:"content_hash,omitempty" json:"content_hash,omitempty"`
	LinkedAt    time.Time   `toml:"linked_at" json:"linked_at"`
}

// Store manages canonical skill storage and atomic manifest persistence.
type Store struct {
	mu      sync.RWMutex
	homeDir string
}

// DefaultHomeDir resolves SKILLDECK_HOME or falls back to ~/.skilldeck.
func DefaultHomeDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv(EnvHome)); env != "" {
		return filepath.Abs(expandHome(env, ""))
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(userHome, ".skilldeck"), nil
}

// New creates a Store rooted at homeDir. If homeDir is empty, DefaultHomeDir is used.
func New(homeDir string) (*Store, error) {
	if strings.TrimSpace(homeDir) == "" {
		var err error
		homeDir, err = DefaultHomeDir()
		if err != nil {
			return nil, err
		}
	}
	absHome, err := filepath.Abs(homeDir)
	if err != nil {
		return nil, fmt.Errorf("resolve store home %s: %w", homeDir, err)
	}
	return &Store{homeDir: absHome}, nil
}

// HomeDir returns the root directory (~/.skilldeck or SKILLDECK_HOME).
func (s *Store) HomeDir() string {
	return s.homeDir
}

// StoreDir returns the canonical skills directory (<home>/store).
func (s *Store) StoreDir() string {
	return filepath.Join(s.homeDir, StoreDirName)
}

// ManifestPath returns the full path to manifest.toml.
func (s *Store) ManifestPath() string {
	return filepath.Join(s.homeDir, ManifestFileName)
}

// CanonicalSkillDir returns <home>/store/<id>.
func (s *Store) CanonicalSkillDir(id string) string {
	return filepath.Join(s.StoreDir(), id)
}

// ResolveSkillDir returns the physical directory for a skill record.
// Tracked-in-place skills resolve to their OriginalPath / StorePath; canonical skills resolve to <home>/store/<id>.
func (s *Store) ResolveSkillDir(skill SkillRecord) string {
	if skill.StorePath != "" {
		return filepath.Clean(skill.StorePath)
	}
	if skill.SourceType == SourceLocalTracked && skill.OriginalPath != "" {
		return filepath.Clean(skill.OriginalPath)
	}
	return s.CanonicalSkillDir(skill.ID)
}

// EnsureLayout creates the home and store directories if absent.
func (s *Store) EnsureLayout() error {
	if err := os.MkdirAll(s.StoreDir(), 0o755); err != nil {
		return fmt.Errorf("create store dir %s: %w", s.StoreDir(), err)
	}
	return nil
}

// NewManifest returns an initialized empty manifest at CurrentSchemaVersion.
func NewManifest() *Manifest {
	return &Manifest{
		SchemaVersion: CurrentSchemaVersion,
		Settings: Settings{
			DefaultLinkMode: linker.ModeAuto,
			CustomScanPaths: []string{},
		},
		CustomAgents: []CustomAgentConfig{},
		Workspaces:   []WorkspaceRecord{},
		Skills:       []SkillRecord{},
	}
}

// Load reads and parses manifest.toml. If it does not exist yet, a clean empty Manifest is returned.
func (s *Store) Load() (*Manifest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadUnlocked()
}

func (s *Store) loadUnlocked() (*Manifest, error) {
	data, err := os.ReadFile(s.ManifestPath())
	if errors.Is(err, os.ErrNotExist) {
		return NewManifest(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", s.ManifestPath(), err)
	}

	m := NewManifest()
	if err := toml.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", s.ManifestPath(), err)
	}
	if m.SchemaVersion == 0 {
		m.SchemaVersion = CurrentSchemaVersion
	}
	if m.Settings.DefaultLinkMode == "" {
		m.Settings.DefaultLinkMode = linker.ModeAuto
	}
	if m.Settings.CustomScanPaths == nil {
		m.Settings.CustomScanPaths = []string{}
	}
	if m.CustomAgents == nil {
		m.CustomAgents = []CustomAgentConfig{}
	}
	if m.Workspaces == nil {
		m.Workspaces = []WorkspaceRecord{}
	}
	if m.Skills == nil {
		m.Skills = []SkillRecord{}
	}
	for i := range m.Skills {
		if m.Skills[i].Projections == nil {
			m.Skills[i].Projections = []Projection{}
		}
	}
	return m, nil
}

// Save atomically writes manifest.toml using a temp file in the same directory + Sync + Rename.
func (s *Store) Save(m *Manifest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveUnlocked(m)
}

func (s *Store) saveUnlocked(m *Manifest) error {
	if err := s.EnsureLayout(); err != nil {
		return err
	}
	if m.SchemaVersion == 0 {
		m.SchemaVersion = CurrentSchemaVersion
	}
	if m.Settings.DefaultLinkMode == "" {
		m.Settings.DefaultLinkMode = linker.ModeAuto
	}

	// Deterministic ordering for clean diffs and reproducible output.
	sort.Slice(m.Skills, func(i, j int) bool {
		return m.Skills[i].ID < m.Skills[j].ID
	})
	for i := range m.Skills {
		sort.Slice(m.Skills[i].Projections, func(a, b int) bool {
			pa, pb := m.Skills[i].Projections[a], m.Skills[i].Projections[b]
			if pa.TargetType != pb.TargetType {
				return pa.TargetType < pb.TargetType
			}
			if pa.TargetID != pb.TargetID {
				return pa.TargetID < pb.TargetID
			}
			return pa.TargetPath < pb.TargetPath
		})
	}
	sort.Slice(m.Workspaces, func(i, j int) bool {
		return m.Workspaces[i].Path < m.Workspaces[j].Path
	})

	data, err := toml.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}

	header := "# SkillDeck / SkillX declarative state manifest — managed by `sd`.\n"
	payload := append([]byte(header), data...)

	tmp, err := os.CreateTemp(s.homeDir, ".manifest-*.toml.tmp")
	if err != nil {
		return fmt.Errorf("create temp manifest: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp manifest: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp manifest: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp manifest: %w", err)
	}

	if err := os.Rename(tmpPath, s.ManifestPath()); err != nil {
		return fmt.Errorf("commit manifest %s: %w", s.ManifestPath(), err)
	}
	cleanup = false
	return nil
}

// Update atomically loads, transforms, and persists manifest.toml under the store mutex.
func (s *Store) Update(fn func(m *Manifest) error) (*Manifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, err := s.loadUnlocked()
	if err != nil {
		return nil, err
	}
	if err := fn(m); err != nil {
		return nil, err
	}
	if err := s.saveUnlocked(m); err != nil {
		return nil, err
	}
	return m, nil
}

// FindSkill returns a pointer to the skill matching id (or exact name if id lookup misses).
func (m *Manifest) FindSkill(id string) (*SkillRecord, int) {
	for i := range m.Skills {
		if m.Skills[i].ID == id {
			return &m.Skills[i], i
		}
	}
	return nil, -1
}

// UpsertSkill inserts or updates a skill record by ID.
func (m *Manifest) UpsertSkill(rec SkillRecord) {
	if rec.Projections == nil {
		rec.Projections = []Projection{}
	}
	for i := range m.Skills {
		if m.Skills[i].ID == rec.ID {
			m.Skills[i] = rec
			return
		}
	}
	m.Skills = append(m.Skills, rec)
}

// DeleteSkill removes a skill by ID and returns true if removed.
func (m *Manifest) DeleteSkill(id string) bool {
	for i := range m.Skills {
		if m.Skills[i].ID == id {
			m.Skills = append(m.Skills[:i], m.Skills[i+1:]...)
			return true
		}
	}
	return false
}

// UpsertProjection adds or replaces a projection matching TargetPath (or TargetType+TargetID+AgentID).
func (r *SkillRecord) UpsertProjection(p Projection) {
	for i := range r.Projections {
		cur := r.Projections[i]
		if cur.TargetPath == p.TargetPath ||
			(cur.TargetType == p.TargetType && cur.TargetID == p.TargetID && cur.AgentID == p.AgentID) {
			r.Projections[i] = p
			return
		}
	}
	r.Projections = append(r.Projections, p)
}

// RemoveProjectionByPath removes a projection matching targetPath.
func (r *SkillRecord) RemoveProjectionByPath(targetPath string) bool {
	clean := filepath.Clean(targetPath)
	for i := range r.Projections {
		if filepath.Clean(r.Projections[i].TargetPath) == clean {
			r.Projections = append(r.Projections[:i], r.Projections[i+1:]...)
			return true
		}
	}
	return false
}

// AddWorkspace registers a workspace root idempotently.
func (m *Manifest) AddWorkspace(path, name string) (WorkspaceRecord, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return WorkspaceRecord{}, fmt.Errorf("resolve workspace %s: %w", path, err)
	}
	clean := filepath.Clean(abs)
	if name == "" {
		name = filepath.Base(clean)
	}
	for i := range m.Workspaces {
		if filepath.Clean(m.Workspaces[i].Path) == clean {
			return m.Workspaces[i], nil
		}
	}
	rec := WorkspaceRecord{
		Path:    clean,
		Name:    name,
		AddedAt: time.Now().UTC(),
	}
	m.Workspaces = append(m.Workspaces, rec)
	return rec, nil
}

// RemoveWorkspace unregisters a workspace root by path.
func (m *Manifest) RemoveWorkspace(path string) bool {
	clean := filepath.Clean(path)
	if abs, err := filepath.Abs(path); err == nil {
		clean = filepath.Clean(abs)
	}
	for i := range m.Workspaces {
		if filepath.Clean(m.Workspaces[i].Path) == clean {
			m.Workspaces = append(m.Workspaces[:i], m.Workspaces[i+1:]...)
			return true
		}
	}
	return false
}

// UniqueID generates a collision-free slug ID from a skill name within manifest.
func (m *Manifest) UniqueID(name string) string {
	base := parser.Slugify(name)
	if base == "" {
		base = "skill"
	}
	if _, idx := m.FindSkill(base); idx == -1 {
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if _, idx := m.FindSkill(candidate); idx == -1 {
			return candidate
		}
	}
}

func expandHome(p, userHome string) string {
	if !strings.HasPrefix(p, "~") {
		return p
	}
	if userHome == "" {
		var err error
		userHome, err = os.UserHomeDir()
		if err != nil {
			return p
		}
	}
	if p == "~" {
		return userHome
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(userHome, p[2:])
	}
	return p
}
