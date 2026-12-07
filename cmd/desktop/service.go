package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/skillx/skilldeck/internal/core"
	"github.com/skillx/skilldeck/internal/core/discovery"
	"github.com/skillx/skilldeck/internal/core/doctor"
	"github.com/skillx/skilldeck/internal/core/fetcher"
	"github.com/skillx/skilldeck/internal/core/store"
	"github.com/skillx/skilldeck/internal/metaskill"
	"github.com/skillx/skilldeck/internal/updater"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// WorkbenchSnapshot bundles the full workbench state for instant hydration and live sync.
type WorkbenchSnapshot struct {
	Skills     []core.SkillView     `json:"skills"`
	Agents     []core.AgentView     `json:"agents"`
	Workspaces []core.WorkspaceView `json:"workspaces"`
	Scan       *discovery.ScanResult `json:"scan"`
	Doctor     *doctor.Report       `json:"doctor"`
	Settings   *core.SettingsView   `json:"settings"`
	Platform   string               `json:"platform"`
}

// AddPreviewDTO is a serializable preview of candidate skills discovered from a URL or local path.
type AddPreviewDTO struct {
	Spec       fetcher.SourceSpec       `json:"spec"`
	Method     string                   `json:"method"`
	Candidates []fetcher.CandidateSkill `json:"candidates"`
}

// SkillService exposes internal/core operations as a Wails v3 Service and HTTP JSON API backend.
type SkillService struct {
	mgr      *core.Manager
	app      *application.App
	onChange func(reason string)
}

// NewSkillService constructs a SkillService backed by core.Manager.
func NewSkillService(mgr *core.Manager) *SkillService {
	return &SkillService{mgr: mgr}
}

// setApp attaches the Wails v3 application instance for native dialogs and events.
func (s *SkillService) setApp(app *application.App) {
	s.app = app
}

// setOnChange registers a callback triggered whenever a mutation completes.
func (s *SkillService) setOnChange(fn func(reason string)) {
	s.onChange = fn
}

func (s *SkillService) notify(reason string) {
	if s.onChange != nil {
		s.onChange(reason)
	}
}

// GetOverview returns the complete workbench snapshot in a single round-trip.
func (s *SkillService) GetOverview() (*WorkbenchSnapshot, error) {
	skills, err := s.mgr.ListSkills(core.ListFilter{})
	if err != nil {
		return nil, err
	}
	agents, err := s.mgr.ListAgents()
	if err != nil {
		return nil, err
	}
	workspaces, err := s.mgr.ListWorkspaces()
	if err != nil {
		return nil, err
	}
	scanRes, err := s.mgr.Scan()
	if err != nil {
		scanRes = &discovery.ScanResult{ScannedRoots: []string{}, Unmanaged: []discovery.DiscoveredSkill{}}
	}
	docReport, err := s.mgr.DoctorCheck()
	if err != nil {
		docReport = &doctor.Report{Healthy: true, Issues: []doctor.Issue{}}
	}
	settings, err := s.mgr.GetSettings()
	if err != nil {
		return nil, err
	}

	return &WorkbenchSnapshot{
		Skills:     skills,
		Agents:     agents,
		Workspaces: workspaces,
		Scan:       scanRes,
		Doctor:     docReport,
		Settings:   settings,
		Platform:   runtime.GOOS,
	}, nil
}

// ListSkills lists managed skills filtered by optional criteria.
func (s *SkillService) ListSkills(filter core.ListFilter) ([]core.SkillView, error) {
	return s.mgr.ListSkills(filter)
}

// SearchSkills searches managed skills by query string.
func (s *SkillService) SearchSkills(query string) ([]core.SkillView, error) {
	return s.mgr.SearchSkills(query)
}

// InspectSkill returns full metadata, rendered markdown body, validation findings, and bundled file tree.
func (s *SkillService) InspectSkill(id string) (*core.SkillDetail, error) {
	return s.mgr.InspectSkill(id)
}

// ReadSkillFile reads a single file inside a skill directory for read-only preview.
func (s *SkillService) ReadSkillFile(id, relPath string) (*core.SkillFileContent, error) {
	return s.mgr.ReadSkillFile(id, relPath)
}

// LinkSkill projects a skill to an agent or workspace target.
func (s *SkillService) LinkSkill(req core.LinkRequest) (*core.ProjectionView, error) {
	proj, err := s.mgr.LinkSkill(req)
	if err != nil {
		return nil, err
	}
	s.notify("link")
	return proj, nil
}

// UnlinkSkill safely removes a skill projection from an agent or workspace target.
func (s *SkillService) UnlinkSkill(req core.UnlinkRequest) error {
	if err := s.mgr.UnlinkSkill(req); err != nil {
		return err
	}
	s.notify("unlink")
	return nil
}

// PreviewAdd fetches and inspects a GitHub URL, git repository, or local directory for skills.
func (s *SkillService) PreviewAdd(ctx context.Context, source string) (*AddPreviewDTO, error) {
	preview, err := s.mgr.PreviewAdd(ctx, source)
	if err != nil {
		return nil, err
	}
	defer preview.Cleanup()
	return &AddPreviewDTO{
		Spec:       preview.Spec,
		Method:     preview.Method,
		Candidates: preview.Candidates,
	}, nil
}

// InstallSource installs selected skills from a remote or local source and optionally links them.
func (s *SkillService) InstallSource(ctx context.Context, req core.AddRequest) (*core.AddResult, error) {
	res, err := s.mgr.Add(ctx, req)
	if err != nil {
		return nil, err
	}
	s.notify("install")
	return res, nil
}

// UpdateSkill re-fetches upstream updates for a git-sourced skill.
func (s *SkillService) UpdateSkill(ctx context.Context, id string) (*core.SkillView, error) {
	sv, err := s.mgr.UpdateSkill(ctx, id)
	if err != nil {
		return nil, err
	}
	s.notify("update")
	return sv, nil
}

// RemoveSkill unlinks and removes a managed skill (preserving local-tracked files).
func (s *SkillService) RemoveSkill(id string) error {
	if err := s.mgr.RemoveSkill(id); err != nil {
		return err
	}
	s.notify("remove")
	return nil
}

// ScanScattered scans global agent dirs, workspaces, and custom paths for unmanaged skills.
func (s *SkillService) ScanScattered() (*discovery.ScanResult, error) {
	return s.mgr.Scan()
}

// AdoptSkill atomically adopts an unmanaged skill into the canonical store and leaves a safe link.
func (s *SkillService) AdoptSkill(path, skillID string, preferCopy, allowRename bool) (*core.SkillView, error) {
	sv, err := s.mgr.Adopt(path, discovery.AdoptOptions{
		SkillID:     skillID,
		PreferCopy:  preferCopy,
		AllowRename: allowRename,
	})
	if err != nil {
		return nil, err
	}
	s.notify("adopt")
	return sv, nil
}

// AdoptAll adopts all eligible unmanaged skills safely.
func (s *SkillService) AdoptAll(preferCopy, allowRename bool) (*core.AdoptAllResult, error) {
	res, err := s.mgr.AdoptAll(discovery.AdoptOptions{
		PreferCopy:  preferCopy,
		AllowRename: allowRename,
	})
	if err != nil {
		return nil, err
	}
	s.notify("adopt-all")
	return res, nil
}

// AppVersion returns the running desktop build version.
func (s *SkillService) AppVersion() string {
	return Version
}

// CheckForUpdate asks GitHub Releases whether a newer desktop build exists.
func (s *SkillService) CheckForUpdate() (*updater.Info, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return updater.New(Version).Check(ctx)
}

// InstallUpdate downloads, verifies and installs the latest build; call RestartApp to switch to it.
func (s *SkillService) InstallUpdate() (*updater.Info, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	u := updater.New(Version)
	info, err := u.Check(ctx)
	if err != nil {
		return nil, err
	}
	if err := u.Install(ctx, info); err != nil {
		return nil, err
	}
	return info, nil
}

// RestartApp relaunches the desktop app (used after InstallUpdate).
func (s *SkillService) RestartApp() error {
	if s.app == nil {
		return errors.New("restart is only available in the desktop app; restart the server manually")
	}
	if err := updater.Restart(); err != nil {
		return err
	}
	s.app.Quit()
	return nil
}

// MergeDuplicate replaces a duplicate copy of a managed skill with a link; the copy is moved to backups.
func (s *SkillService) MergeDuplicate(path string, force bool) (*core.MergeResult, error) {
	res, err := s.mgr.Merge(path, force)
	if err != nil {
		return nil, err
	}
	s.notify("merge")
	return res, nil
}

// TrackSkill indexes a skill directory in-place without moving physical files.
func (s *SkillService) TrackSkill(path, skillID string, allowRename bool) (*core.SkillView, error) {
	sv, err := s.mgr.Track(path, discovery.TrackOptions{
		SkillID:     skillID,
		AllowRename: allowRename,
	})
	if err != nil {
		return nil, err
	}
	s.notify("track")
	return sv, nil
}

// ScaffoldSkill creates a new validated SKILL.md skill template.
func (s *SkillService) ScaffoldSkill(req core.ScaffoldRequest) (*core.SkillView, error) {
	sv, err := s.mgr.ScaffoldSkill(req)
	if err != nil {
		return nil, err
	}
	s.notify("scaffold")
	return sv, nil
}

// InstallMetaSkill installs the embedded skill-manager meta-skill to detected or selected agents.
func (s *SkillService) InstallMetaSkill(targets []string, force bool) (*metaskill.InstallResult, error) {
	res, err := metaskill.Install(s.mgr, targets, force)
	if err != nil {
		return nil, err
	}
	s.notify("install-meta")
	return res, nil
}

// AddWorkspace registers a project workspace root.
func (s *SkillService) AddWorkspace(path, name string) (store.WorkspaceRecord, error) {
	rec, err := s.mgr.AddWorkspace(path, name)
	if err != nil {
		return store.WorkspaceRecord{}, err
	}
	s.notify("workspace-add")
	return rec, nil
}

// RemoveWorkspace unregisters a project workspace root.
func (s *SkillService) RemoveWorkspace(path string) error {
	if err := s.mgr.RemoveWorkspace(path); err != nil {
		return err
	}
	s.notify("workspace-remove")
	return nil
}

// RunDoctor executes a full health check across managed skills and projections.
func (s *SkillService) RunDoctor() (*doctor.Report, error) {
	return s.mgr.DoctorCheck()
}

// FixDoctor safely repairs auto-fixable issues (or one specific issueID when non-empty).
func (s *SkillService) FixDoctor(issueID string) (*doctor.Report, error) {
	rep, err := s.mgr.DoctorFix(issueID)
	if err != nil {
		return nil, err
	}
	s.notify("doctor-fix")
	return rep, nil
}

// GetSettings returns global settings, custom agents, and store paths.
func (s *SkillService) GetSettings() (*core.SettingsView, error) {
	return s.mgr.GetSettings()
}

// UpdateSettings persists global settings and custom agent adapters.
func (s *SkillService) UpdateSettings(settings store.Settings, customAgents []store.CustomAgentConfig) (*core.SettingsView, error) {
	sv, err := s.mgr.UpdateSettings(settings, customAgents)
	if err != nil {
		return nil, err
	}
	s.notify("settings")
	return sv, nil
}

// PickDirectory opens a native OS folder picker dialog when running inside Wails v3 desktop mode.
func (s *SkillService) PickDirectory(title string) (string, error) {
	if s.app == nil {
		return "", errors.New("native directory picker is only available in desktop mode; enter a path directly")
	}
	if strings.TrimSpace(title) == "" {
		title = "Choose Directory"
	}
	path, err := s.app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:                title,
		CanChooseDirectories: true,
		CanChooseFiles:       false,
		CanCreateDirectories: false,
	}).PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// RevealInFileManager opens the OS file browser pointing at path.
func (s *SkillService) RevealInFileManager(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("path not found: %w", err)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", abs)
	case "windows":
		cmd = exec.Command("explorer", "/select,"+abs)
	default:
		target := abs
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			target = filepath.Dir(abs)
		}
		cmd = exec.Command("xdg-open", target)
	}
	return cmd.Start()
}

// OpenInEditor launches a code editor or system default app for the given skill directory or file.
func (s *SkillService) OpenInEditor(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("path not found: %w", err)
	}

	// Prefer popular desktop editors or explicit $VISUAL / $EDITOR.
	for _, envKey := range []string{"VISUAL", "EDITOR"} {
		if ed := strings.TrimSpace(os.Getenv(envKey)); ed != "" {
			parts := strings.Fields(ed)
			if len(parts) > 0 {
				if bin, err := exec.LookPath(parts[0]); err == nil {
					args := append(parts[1:], abs)
					return exec.Command(bin, args...).Start()
				}
			}
		}
	}
	for _, candidate := range []string{"cursor", "code", "zed"} {
		if bin, err := exec.LookPath(candidate); err == nil {
			return exec.Command(bin, abs).Start()
		}
	}

	// OS default opener fallback.
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", abs).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", abs).Start()
	default:
		return exec.Command("xdg-open", abs).Start()
	}
}
