import { Events } from '@wailsio/runtime'
import * as SkillService from '@bindings/github.com/skillx/skilldeck/cmd/desktop/skillservice'
import * as coreModels from '@bindings/github.com/skillx/skilldeck/internal/core/models'
import * as storeModels from '@bindings/github.com/skillx/skilldeck/internal/core/store/models'
import type {
  AddPreviewDTO,
  AddResult,
  AdoptAllResult,
  CustomAgentConfig,
  DoctorReport,
  InstallMetaResult,
  MergeResult,
  UpdateInfo,
  ProjectionView,
  ScanResult,
  Settings,
  SettingsView,
  SkillDetail,
  SkillFileContent,
  SkillView,
  WorkbenchSnapshot,
} from './types'

declare global {
  interface Window {
    _wails?: {
      flags?: Record<string, unknown>
      environment?: {
        OS?: string
      }
    }
    wails?: unknown
  }
}

export function isWailsDesktop(): boolean {
  if (typeof window === 'undefined') return false
  const modeMeta = document.querySelector('meta[name="skilldeck-mode"]')?.getAttribute('content')
  if (modeMeta === 'web') return false
  if (window.location.protocol === 'wails:') return true
  if (
    window.location.hostname === 'wails.localhost' ||
    window.location.hostname.endsWith('.wails.localhost')
  ) {
    return true
  }
  return Boolean(window._wails?.flags || window._wails?.environment?.OS)
}

async function httpJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
  const text = await res.text()
  const parsed = text ? JSON.parse(text) : {}
  if (!res.ok) {
    throw new Error(parsed?.error || `Request failed (${res.status})`)
  }
  return parsed as T
}

function asPlain<T>(value: unknown): T {
  return value as T
}

export const api = {
  async getOverview(): Promise<WorkbenchSnapshot> {
    if (isWailsDesktop()) {
      const snap = await SkillService.GetOverview()
      if (!snap) throw new Error('Empty snapshot returned')
      return asPlain<WorkbenchSnapshot>(snap)
    }
    return httpJSON<WorkbenchSnapshot>('/api/overview')
  },

  async inspectSkill(id: string): Promise<SkillDetail> {
    if (isWailsDesktop()) {
      const detail = await SkillService.InspectSkill(id)
      if (!detail) throw new Error(`Skill ${id} not found`)
      return asPlain<SkillDetail>(detail)
    }
    return httpJSON<SkillDetail>(`/api/skills/${encodeURIComponent(id)}`)
  },

  async readSkillFile(id: string, relPath: string): Promise<SkillFileContent> {
    if (isWailsDesktop()) {
      const fc = await SkillService.ReadSkillFile(id, relPath)
      if (!fc) throw new Error('File preview unavailable')
      return asPlain<SkillFileContent>(fc)
    }
    return httpJSON<SkillFileContent>(
      `/api/skills/${encodeURIComponent(id)}/file?path=${encodeURIComponent(relPath)}`,
    )
  },

  async linkSkill(req: {
    skillId: string
    target: string
    agentId?: string
    preferCopy?: boolean
  }): Promise<ProjectionView> {
    if (isWailsDesktop()) {
      const proj = await SkillService.LinkSkill(
        new coreModels.LinkRequest({
          SkillID: req.skillId,
          Target: req.target,
          AgentID: req.agentId ?? '',
          PreferCopy: Boolean(req.preferCopy),
        }),
      )
      return asPlain<ProjectionView>(proj)
    }
    return httpJSON<ProjectionView>('/api/link', {
      method: 'POST',
      body: JSON.stringify({
        SkillID: req.skillId,
        Target: req.target,
        AgentID: req.agentId ?? '',
        PreferCopy: Boolean(req.preferCopy),
      }),
    })
  },

  async unlinkSkill(req: {
    skillId: string
    target?: string
    agentId?: string
    targetPath?: string
  }): Promise<void> {
    if (isWailsDesktop()) {
      await SkillService.UnlinkSkill(
        new coreModels.UnlinkRequest({
          SkillID: req.skillId,
          Target: req.target ?? '',
          AgentID: req.agentId ?? '',
          TargetPath: req.targetPath ?? '',
        }),
      )
      return
    }
    await httpJSON('/api/unlink', {
      method: 'POST',
      body: JSON.stringify({
        SkillID: req.skillId,
        Target: req.target ?? '',
        AgentID: req.agentId ?? '',
        TargetPath: req.targetPath ?? '',
      }),
    })
  },

  async previewAdd(source: string): Promise<AddPreviewDTO> {
    if (isWailsDesktop()) {
      const preview = await SkillService.PreviewAdd(source)
      if (!preview) throw new Error('No preview returned')
      return asPlain<AddPreviewDTO>(preview)
    }
    return httpJSON<AddPreviewDTO>('/api/preview-add', {
      method: 'POST',
      body: JSON.stringify({ source }),
    })
  },

  async installSource(req: {
    source: string
    selectedIds: string[]
    targets: string[]
    overwrite?: boolean
    preferCopy?: boolean
  }): Promise<AddResult> {
    if (isWailsDesktop()) {
      const res = await SkillService.InstallSource(
        new coreModels.AddRequest({
          Source: req.source,
          SelectedIDs: req.selectedIds,
          Targets: req.targets,
          Overwrite: Boolean(req.overwrite),
          PreferCopy: Boolean(req.preferCopy),
        }),
      )
      return asPlain<AddResult>(res)
    }
    return httpJSON<AddResult>('/api/install', {
      method: 'POST',
      body: JSON.stringify({
        Source: req.source,
        SelectedIDs: req.selectedIds,
        Targets: req.targets,
        Overwrite: Boolean(req.overwrite),
        PreferCopy: Boolean(req.preferCopy),
      }),
    })
  },

  async updateSkill(id: string): Promise<SkillView> {
    if (isWailsDesktop()) {
      const sv = await SkillService.UpdateSkill(id)
      return asPlain<SkillView>(sv)
    }
    return httpJSON<SkillView>('/api/update', {
      method: 'POST',
      body: JSON.stringify({ id }),
    })
  },

  async removeSkill(id: string): Promise<void> {
    if (isWailsDesktop()) {
      await SkillService.RemoveSkill(id)
      return
    }
    await httpJSON('/api/remove', {
      method: 'POST',
      body: JSON.stringify({ id }),
    })
  },

  async scanScattered(): Promise<ScanResult> {
    if (isWailsDesktop()) {
      const res = await SkillService.ScanScattered()
      return asPlain<ScanResult>(res)
    }
    return httpJSON<ScanResult>('/api/scan', { method: 'POST' })
  },

  async adoptSkill(
    path: string,
    skillId = '',
    preferCopy = false,
    allowRename = false,
  ): Promise<SkillView> {
    if (isWailsDesktop()) {
      const sv = await SkillService.AdoptSkill(path, skillId, preferCopy, allowRename)
      return asPlain<SkillView>(sv)
    }
    return httpJSON<SkillView>('/api/adopt', {
      method: 'POST',
      body: JSON.stringify({
        path,
        skill_id: skillId,
        prefer_copy: preferCopy,
        allow_rename: allowRename,
      }),
    })
  },

  async adoptAll(preferCopy = false, allowRename = false): Promise<AdoptAllResult> {
    if (isWailsDesktop()) {
      const res = await SkillService.AdoptAll(preferCopy, allowRename)
      return asPlain<AdoptAllResult>(res)
    }
    return httpJSON<AdoptAllResult>('/api/adopt-all', {
      method: 'POST',
      body: JSON.stringify({ prefer_copy: preferCopy, allow_rename: allowRename }),
    })
  },

  async mergeDuplicate(path: string, force = false): Promise<MergeResult> {
    if (isWailsDesktop()) {
      return asPlain<MergeResult>(await SkillService.MergeDuplicate(path, force))
    }
    return httpJSON<MergeResult>('/api/merge', { method: 'POST', body: JSON.stringify({ path, force }) })
  },

  async appVersion(): Promise<string> {
    if (isWailsDesktop()) return SkillService.AppVersion()
    return (await httpJSON<{ version: string }>('/api/version')).version
  },

  async checkForUpdate(): Promise<UpdateInfo> {
    if (isWailsDesktop()) return asPlain<UpdateInfo>(await SkillService.CheckForUpdate())
    return httpJSON<UpdateInfo>('/api/app-update')
  },

  async installUpdate(): Promise<UpdateInfo> {
    if (isWailsDesktop()) return asPlain<UpdateInfo>(await SkillService.InstallUpdate())
    return httpJSON<UpdateInfo>('/api/app-update', { method: 'POST' })
  },

  async restartApp(): Promise<void> {
    if (isWailsDesktop()) return SkillService.RestartApp()
    await httpJSON('/api/restart', { method: 'POST' })
  },

  async trackSkill(path: string, skillId = '', allowRename = false): Promise<SkillView> {
    if (isWailsDesktop()) {
      const sv = await SkillService.TrackSkill(path, skillId, allowRename)
      return asPlain<SkillView>(sv)
    }
    return httpJSON<SkillView>('/api/track', {
      method: 'POST',
      body: JSON.stringify({ path, skill_id: skillId, allow_rename: allowRename }),
    })
  },

  async scaffoldSkill(req: {
    name: string
    description: string
    license?: string
    author?: string
    tags?: string[]
    targets?: string[]
    outputDir?: string
  }): Promise<SkillView> {
    if (isWailsDesktop()) {
      const sv = await SkillService.ScaffoldSkill(
        new coreModels.ScaffoldRequest({
          Name: req.name,
          Description: req.description,
          License: req.license ?? 'MIT',
          Author: req.author ?? '',
          Tags: req.tags ?? [],
          Targets: req.targets ?? [],
          OutputDir: req.outputDir ?? '',
        }),
      )
      return asPlain<SkillView>(sv)
    }
    return httpJSON<SkillView>('/api/scaffold', {
      method: 'POST',
      body: JSON.stringify({
        Name: req.name,
        Description: req.description,
        License: req.license ?? 'MIT',
        Author: req.author ?? '',
        Tags: req.tags ?? [],
        Targets: req.targets ?? [],
        OutputDir: req.outputDir ?? '',
      }),
    })
  },

  async installMetaSkill(targets: string[] = [], force = false): Promise<InstallMetaResult> {
    if (isWailsDesktop()) {
      const res = await SkillService.InstallMetaSkill(targets, force)
      return asPlain<InstallMetaResult>(res)
    }
    return httpJSON<InstallMetaResult>('/api/install-meta', {
      method: 'POST',
      body: JSON.stringify({ targets, force }),
    })
  },

  async addWorkspace(path: string, name = ''): Promise<void> {
    if (isWailsDesktop()) {
      await SkillService.AddWorkspace(path, name)
      return
    }
    await httpJSON('/api/workspaces/add', {
      method: 'POST',
      body: JSON.stringify({ path, name }),
    })
  },

  async removeWorkspace(path: string): Promise<void> {
    if (isWailsDesktop()) {
      await SkillService.RemoveWorkspace(path)
      return
    }
    await httpJSON('/api/workspaces/remove', {
      method: 'POST',
      body: JSON.stringify({ path }),
    })
  },

  async fixDoctor(issueId = ''): Promise<DoctorReport> {
    if (isWailsDesktop()) {
      const rep = await SkillService.FixDoctor(issueId)
      return asPlain<DoctorReport>(rep)
    }
    return httpJSON<DoctorReport>('/api/doctor/fix', {
      method: 'POST',
      body: JSON.stringify({ issue_id: issueId }),
    })
  },

  async updateSettings(
    settings: Settings,
    customAgents: CustomAgentConfig[],
  ): Promise<SettingsView> {
    if (isWailsDesktop()) {
      const sModel = new storeModels.Settings({
        default_link_mode: settings.default_link_mode as never,
        custom_scan_paths: settings.custom_scan_paths,
      })
      const aModels = customAgents.map(
        (c) =>
          new storeModels.CustomAgentConfig({
            id: c.id,
            display_name: c.display_name,
            global_dirs: c.global_dirs,
            project_rel_dirs: c.project_rel_dirs ?? [],
          }),
      )
      const res = await SkillService.UpdateSettings(sModel, aModels)
      return asPlain<SettingsView>(res)
    }
    return httpJSON<SettingsView>('/api/settings', {
      method: 'POST',
      body: JSON.stringify({ settings, custom_agents: customAgents }),
    })
  },

  async revealInFileManager(path: string): Promise<void> {
    if (isWailsDesktop()) {
      await SkillService.RevealInFileManager(path)
      return
    }
    await httpJSON('/api/reveal', { method: 'POST', body: JSON.stringify({ path }) })
  },

  async openInEditor(path: string): Promise<void> {
    if (isWailsDesktop()) {
      await SkillService.OpenInEditor(path)
      return
    }
    await httpJSON('/api/open-editor', { method: 'POST', body: JSON.stringify({ path }) })
  },

  async pickDirectory(title: string): Promise<string | null> {
    if (!isWailsDesktop()) return null
    const selected = await SkillService.PickDirectory(title)
    return selected || null
  },

  subscribeLiveSync(onChanged: () => void, onFilesDropped: (paths: string[]) => void): () => void {
    if (isWailsDesktop()) {
      const offChanged = Events.On('skilldeck:changed', () => {
        onChanged()
      })
      const offDropped = Events.On('skilldeck:files-dropped', (ev) => {
        const data = ev?.data
        if (Array.isArray(data) && data.length > 0) {
          const flat = Array.isArray(data[0]) ? (data[0] as string[]) : (data as string[])
          if (flat.length > 0) {
            onFilesDropped(flat)
          }
        }
      })
      return () => {
        offChanged()
        offDropped()
      }
    }

    // Web server mode: subscribe to SSE stream for live CLI/MCP sync.
    let closed = false
    const es = new EventSource('/api/events')
    es.addEventListener('changed', () => {
      if (!closed) onChanged()
    })
    return () => {
      closed = true
      es.close()
    }
  },
}

/**
 * Lightweight fuzzy substring + subsequence scorer for instant list and Cmd+K filtering.
 */
export function fuzzyScore(query: string, ...fields: Array<string | undefined>): number {
  const q = query.trim().toLowerCase()
  if (!q) return 1
  const joined = fields.filter(Boolean).join(' ').toLowerCase()
  if (!joined) return 0

  const primary = (fields[0] ?? '').toLowerCase()
  if (primary === q) return 120
  if (primary.startsWith(q)) return 90
  if (primary.includes(q)) return 65
  if (joined.includes(q)) return 45

  // Multi-token check.
  const tokens = q.split(/\s+/).filter(Boolean)
  if (tokens.length > 1 && tokens.every((t) => joined.includes(t))) {
    return 35
  }

  // Ordered subsequence fallback.
  let qi = 0
  for (let i = 0; i < joined.length && qi < q.length; i++) {
    if (joined[i] === q[qi]) qi++
  }
  return qi === q.length ? 20 : 0
}
