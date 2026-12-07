export type LinkMode = 'auto' | 'symlink' | 'junction' | 'copy'
export type LinkStatus = 'ok' | 'missing' | 'broken' | 'conflict' | 'drift' | 'wrong_target'
export type SourceType = 'git' | 'local-adopted' | 'local-tracked' | 'scaffolded'
export type TargetType = 'agent' | 'workspace'
export type Severity = 'error' | 'warning' | 'info'

export interface ValidationIssue {
  severity: 'error' | 'warning'
  code: string
  field?: string
  message: string
}

export interface ProjectionView {
  target_type: TargetType
  target_id: string
  agent_id?: string
  mode: LinkMode
  target_path: string
  status: LinkStatus
  status_message?: string
  resolved_target?: string
  linked_at: string
}

export interface SkillView {
  id: string
  name: string
  description: string
  source_type: SourceType
  source_url?: string
  source_subpath?: string
  source_ref?: string
  original_path?: string
  skill_dir: string
  content_hash: string
  installed_at: string
  updated_at: string
  tags?: string[]
  license?: string
  version?: string
  author?: string
  projections: ProjectionView[]
  error_count: number
  warning_count: number
  healthy: boolean
}

export interface Frontmatter {
  name: string
  description: string
  license?: string
  compatibility?: string
  allowed_tools?: string
  version?: string
  author?: string
  tags?: string[]
  metadata?: Record<string, unknown>
}

export interface FileNode {
  name: string
  rel_path: string
  is_dir: boolean
  size?: number
  children?: FileNode[]
}

export interface SkillFileContent {
  rel_path: string
  size: number
  is_binary: boolean
  truncated: boolean
  content: string
}

export interface SkillDetail extends SkillView {
  frontmatter: Frontmatter
  body: string
  raw_content: string
  issues: ValidationIssue[]
  files: FileNode[]
}

export interface AgentView {
  id: string
  display_name: string
  global_skill_dirs: string[]
  project_skill_rel_dirs: string[]
  primary_global_dir: string
  primary_project_rel_dir: string
  installed: boolean
  custom: boolean
  active_skill_count: number
  active_skill_ids: string[]
}

export interface WorkspaceView {
  path: string
  name: string
  added_at: string
  exists: boolean
  active_skill_count: number
  active_skill_ids: string[]
}

export interface DiscoveredSkill {
  path: string
  name: string
  description?: string
  suggested_id: string
  scope: 'global' | 'workspace' | 'custom'
  agent_id?: string
  workspace_path?: string
  is_link: boolean
  link_target?: string
  has_conflict: boolean
  conflict_with_skill?: string
  /** Byte-identical to the managed skill it collides with; safe to replace with a link. */
  duplicate: boolean
  issues: ValidationIssue[]
}

export interface ScanResult {
  scanned_roots: string[]
  unmanaged: DiscoveredSkill[]
}

export interface DoctorIssue {
  id: string
  kind: string
  severity: Severity
  skill_id?: string
  target_path?: string
  agent_id?: string
  message: string
  remediation?: string
  auto_fixable: boolean
  fixed?: boolean
  fix_error?: string
}

export interface DoctorReport {
  checked_at: string
  skill_count: number
  healthy: boolean
  error_count: number
  warning_count: number
  info_count: number
  fixed_count: number
  issues: DoctorIssue[]
}

export interface CustomAgentConfig {
  id: string
  display_name: string
  global_dirs: string[]
  project_rel_dirs?: string[]
}

export interface Settings {
  default_link_mode: LinkMode
  custom_scan_paths: string[]
}

export interface SettingsView {
  home_dir: string
  store_dir: string
  manifest_path: string
  platform_default_mode: LinkMode
  settings: Settings
  custom_agents: CustomAgentConfig[]
}

export interface WorkbenchSnapshot {
  skills: SkillView[]
  agents: AgentView[]
  workspaces: WorkspaceView[]
  scan: ScanResult
  doctor: DoctorReport
  settings: SettingsView
  platform: string
}

export interface CandidateSkill {
  id: string
  name: string
  description?: string
  rel_path: string
  already_installed: boolean
  issues: ValidationIssue[]
}

export interface AddPreviewDTO {
  spec: {
    raw: string
    kind: string
    owner?: string
    repo?: string
    ref?: string
    subpath?: string
    display_url?: string
  }
  method: string
  candidates: CandidateSkill[]
}

export interface AddResult {
  method: string
  installed: SkillView[]
}

export interface MergeResult {
  skill: SkillView
  path: string
  backup_path: string
}

export interface AdoptAllResult {
  adopted: SkillView[]
  merged: MergeResult[]
  skipped: Array<{ path: string; reason: string }>
}

export interface UpdateInfo {
  current: string
  latest: string
  available: boolean
  notes?: string
  url?: string
  published_at?: string
  can_install: boolean
}

export interface InstallMetaResult {
  skill: SkillView
  linked_targets: string[]
  skipped?: string[]
}

export type NavSection =
  | { kind: 'all' }
  | { kind: 'agent'; agentId: string }
  | { kind: 'scattered' }
  | { kind: 'workspaces'; workspacePath?: string }
  | { kind: 'doctor' }
  | { kind: 'settings' }

export type ThemePreference = 'system' | 'light' | 'dark'
