import { setHomeFromSkillDeckHome } from '@/lib/paths'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { CommandPalette } from '@/components/CommandPalette'
import { DoctorView } from '@/components/DoctorView'
import { InstallDialog } from '@/components/InstallDialog'
import { LeftRail } from '@/components/LeftRail'
import { ScaffoldDialog } from '@/components/ScaffoldDialog'
import { ScatteredView } from '@/components/ScatteredView'
import { SettingsView } from '@/components/SettingsView'
import { SkillDetailPane } from '@/components/SkillDetailPane'
import { SkillListPane } from '@/components/SkillListPane'
import { WorkspacesView } from '@/components/WorkspacesView'
import { api, fuzzyScore, isWailsDesktop } from '@/lib/api'
import { useT } from '@/lib/i18n'
import type {
  AgentView,
  CustomAgentConfig,
  DiscoveredSkill,
  NavSection,
  Settings,
  SkillDetail,
  SkillView,
  SourceType,
  ThemePreference,
  WorkbenchSnapshot,
  WorkspaceView,
} from '@/lib/types'

interface ToastMessage {
  id: number
  text: string
  tone: 'ok' | 'error'
}

const THEME_STORAGE_KEY = 'skillx-theme'

export function App() {
  const { t } = useT()
  const [snapshot, setSnapshot] = useState<WorkbenchSnapshot | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [section, setSection] = useState<NavSection>({ kind: 'all' })
  const [selectedSkillId, setSelectedSkillId] = useState<string | null>(null)
  const [detail, setDetail] = useState<SkillDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)

  const [searchQuery, setSearchQuery] = useState('')
  const [sourceFilter, setSourceFilter] = useState<SourceType | 'all'>('all')
  const [busyKeys, setBusyKeys] = useState<Set<string>>(() => new Set())
  const [viewBusy, setViewBusy] = useState(false)

  const [paletteOpen, setPaletteOpen] = useState(false)
  const [installOpen, setInstallOpen] = useState(false)
  const [installInitialSource, setInstallInitialSource] = useState('')
  const [scaffoldOpen, setScaffoldOpen] = useState(false)
  const [dropActive, setDropActive] = useState(false)
  const [toast, setToast] = useState<ToastMessage | null>(null)

  const [theme, setTheme] = useState<ThemePreference>(() => {
    const saved = localStorage.getItem(THEME_STORAGE_KEY)
    if (saved === 'light' || saved === 'dark' || saved === 'system') return saved
    return 'system'
  })

  const searchInputRef = useRef<HTMLInputElement | null>(null)
  const toastTimerRef = useRef<number | null>(null)

  const showToast = useCallback((text: string, tone: 'ok' | 'error' = 'ok') => {
    if (toastTimerRef.current) window.clearTimeout(toastTimerRef.current)
    setToast({ id: Date.now(), text, tone })
    toastTimerRef.current = window.setTimeout(() => setToast(null), 3200)
  }, [])

  // Theme application (system-aware Light & Dark)
  useEffect(() => {
    localStorage.setItem(THEME_STORAGE_KEY, theme)
    const root = document.documentElement
    const media = window.matchMedia('(prefers-color-scheme: dark)')

    const apply = () => {
      const dark = theme === 'dark' || (theme === 'system' && media.matches)
      root.classList.toggle('dark', dark)
    }
    apply()
    media.addEventListener('change', apply)
    return () => media.removeEventListener('change', apply)
  }, [theme])

  const refreshOverview = useCallback(async () => {
    try {
      const snap = await api.getOverview()
      setHomeFromSkillDeckHome(snap.settings?.home_dir ?? '')
      setSnapshot(snap)
      setLoadError(null)
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : String(err))
    }
  }, [])

  const refreshDetail = useCallback(async (skillId: string | null) => {
    if (!skillId) {
      setDetail(null)
      return
    }
    setDetailLoading(true)
    try {
      const d = await api.inspectSkill(skillId)
      setDetail(d)
    } catch {
      setDetail(null)
    } finally {
      setDetailLoading(false)
    }
  }, [])

  // Initial load + live synchronization across CLI, MCP, and Desktop GUI
  useEffect(() => {
    void refreshOverview()
    const unsubscribe = api.subscribeLiveSync(
      () => {
        void refreshOverview()
      },
      (droppedPaths) => {
        if (droppedPaths.length > 0) {
          setInstallInitialSource(droppedPaths[0])
          setInstallOpen(true)
        }
      },
    )
    return unsubscribe
  }, [refreshOverview])

  // Refresh detail whenever selectedSkillId or snapshot updates
  useEffect(() => {
    if (!selectedSkillId) {
      setDetail(null)
      return
    }
    if (snapshot && !snapshot.skills.some((s) => s.id === selectedSkillId)) {
      setSelectedSkillId(snapshot.skills[0]?.id ?? null)
      return
    }
    void refreshDetail(selectedSkillId)
  }, [selectedSkillId, snapshot, refreshDetail])

  // Filtered skills for middle pane
  const filteredSkills = useMemo<SkillView[]>(() => {
    if (!snapshot) return []
    let list = snapshot.skills

    if (section.kind === 'agent') {
      list = list.filter((sk) =>
        sk.projections.some((p) => p.target_type === 'agent' && p.target_id === section.agentId),
      )
    } else if (section.kind === 'workspaces' && section.workspacePath) {
      list = list.filter((sk) =>
        sk.projections.some(
          (p) => p.target_type === 'workspace' && p.target_id === section.workspacePath,
        ),
      )
    }

    if (sourceFilter !== 'all') {
      list = list.filter((sk) => sk.source_type === sourceFilter)
    }

    if (searchQuery.trim()) {
      return list
        .map((sk) => ({
          sk,
          score: fuzzyScore(searchQuery, sk.name, sk.id, sk.description, (sk.tags ?? []).join(' ')),
        }))
        .filter((x) => x.score > 0)
        .sort((a, b) => b.score - a.score)
        .map((x) => x.sk)
    }
    return list
  }, [snapshot, section, sourceFilter, searchQuery])

  // Auto-select first skill in list views when none is selected
  const isThreePaneSkillView =
    section.kind === 'all' ||
    section.kind === 'agent' ||
    (section.kind === 'workspaces' && Boolean(section.workspacePath))

  useEffect(() => {
    if (!isThreePaneSkillView) return
    if (filteredSkills.length === 0) return
    if (!selectedSkillId || !filteredSkills.some((s) => s.id === selectedSkillId)) {
      setSelectedSkillId(filteredSkills[0].id)
    }
  }, [isThreePaneSkillView, filteredSkills, selectedSkillId])

  // Global keyboard shortcuts (Linear / Raycast ergonomics)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey
      if (mod && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setPaletteOpen((v) => !v)
        return
      }
      if (mod && e.key.toLowerCase() === 'i') {
        e.preventDefault()
        setInstallInitialSource('')
        setInstallOpen(true)
        return
      }
      if (mod && e.key.toLowerCase() === 'n') {
        e.preventDefault()
        setScaffoldOpen(true)
        return
      }

      const tag = (e.target as HTMLElement | null)?.tagName
      const isTyping =
        tag === 'INPUT' || tag === 'TEXTAREA' || (e.target as HTMLElement | null)?.isContentEditable
      if (isTyping || paletteOpen || installOpen || scaffoldOpen) return

      if (e.key === '/') {
        e.preventDefault()
        searchInputRef.current?.focus()
        return
      }

      if (isThreePaneSkillView && filteredSkills.length > 0) {
        if (e.key === 'j' || e.key === 'ArrowDown') {
          e.preventDefault()
          const idx = filteredSkills.findIndex((s) => s.id === selectedSkillId)
          const next = filteredSkills[(idx + 1) % filteredSkills.length]
          setSelectedSkillId(next.id)
        } else if (e.key === 'k' || e.key === 'ArrowUp') {
          e.preventDefault()
          const idx = filteredSkills.findIndex((s) => s.id === selectedSkillId)
          const prev = filteredSkills[(idx - 1 + filteredSkills.length) % filteredSkills.length]
          setSelectedSkillId(prev.id)
        }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [isThreePaneSkillView, filteredSkills, selectedSkillId, paletteOpen, installOpen, scaffoldOpen])

  const withBusyKey = async (key: string, fn: () => Promise<void>) => {
    setBusyKeys((prev) => new Set(prev).add(key))
    try {
      await fn()
    } finally {
      setBusyKeys((prev) => {
        const next = new Set(prev)
        next.delete(key)
        return next
      })
    }
  }

  const handleToggleAgent = async (skillId: string, agent: AgentView, enable: boolean) => {
    await withBusyKey(`${skillId}:${agent.id}`, async () => {
      try {
        if (enable) {
          await api.linkSkill({ skillId, target: agent.id })
          showToast(t('app.enabled', { skill: skillId, agent: agent.display_name }))
        } else {
          await api.unlinkSkill({ skillId, target: agent.id })
          showToast(t('app.disabled', { skill: skillId, agent: agent.display_name }))
        }
        await refreshOverview()
      } catch (err) {
        showToast(err instanceof Error ? err.message : String(err), 'error')
      }
    })
  }

  const handleToggleWorkspace = async (skillId: string, ws: WorkspaceView, enable: boolean) => {
    await withBusyKey(`${skillId}:${ws.path}`, async () => {
      try {
        if (enable) {
          await api.linkSkill({ skillId, target: ws.path })
          showToast(t('app.linkedWs', { skill: skillId, ws: ws.name }))
        } else {
          await api.unlinkSkill({ skillId, target: ws.path })
          showToast(t('app.unlinkedWs', { skill: skillId, ws: ws.name }))
        }
        await refreshOverview()
      } catch (err) {
        showToast(err instanceof Error ? err.message : String(err), 'error')
      }
    })
  }

  const handleListPillToggle = (skill: SkillView, agent: AgentView) => {
    const isActive = skill.projections.some(
      (p) => p.target_type === 'agent' && p.target_id === agent.id,
    )
    void handleToggleAgent(skill.id, agent, !isActive)
  }

  const handleUpdateSkill = async (skillId: string) => {
    await withBusyKey(`update:${skillId}`, async () => {
      try {
        await api.updateSkill(skillId)
        await refreshOverview()
        showToast(t('app.updated', { skill: skillId }))
      } catch (err) {
        showToast(err instanceof Error ? err.message : String(err), 'error')
      }
    })
  }

  const handleRemoveSkill = async (skillId: string) => {
    try {
      await api.removeSkill(skillId)
      showToast(t('app.removed', { skill: skillId }))
      await refreshOverview()
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    }
  }

  // Quiet startup update check; the Settings → Updates section does the install and restart.
  const [updateAvailable, setUpdateAvailable] = useState('')
  useEffect(() => {
    api
      .checkForUpdate()
      .then((info) => info.available && setUpdateAvailable(info.latest))
      .catch(() => {})
  }, [])

  const handleAdopt = async (skill: DiscoveredSkill, allowRename = false) => {
    setViewBusy(true)
    try {
      const adopted = await api.adoptSkill(skill.path, '', false, allowRename)
      await refreshOverview()
      showToast(t('app.adopted', { skill: adopted.id }))
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    } finally {
      setViewBusy(false)
    }
  }

  const handleTrack = async (skill: DiscoveredSkill, allowRename = false) => {
    setViewBusy(true)
    try {
      const tracked = await api.trackSkill(skill.path, '', allowRename)
      await refreshOverview()
      showToast(t('app.tracked', { skill: tracked.id }))
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    } finally {
      setViewBusy(false)
    }
  }

  const handleMerge = async (path: string, force: boolean) => {
    setViewBusy(true)
    try {
      const res = await api.mergeDuplicate(path, force)
      await refreshOverview()
      showToast(t('app.merged', { skill: res.skill.id, path: res.backup_path }))
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    } finally {
      setViewBusy(false)
    }
  }

  const handleAdoptAll = async () => {
    setViewBusy(true)
    try {
      const res = await api.adoptAll(false, false)
      await refreshOverview()
      showToast(
        t('app.adoptedAll', {
          adopted: res.adopted.length,
          merged: res.merged?.length ?? 0,
          skipped: res.skipped.length,
        }),
      )
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    } finally {
      setViewBusy(false)
    }
  }

  const handleDoctorFix = async (issueId = '') => {
    setViewBusy(true)
    try {
      const rep = await api.fixDoctor(issueId)
      await refreshOverview()
      showToast(t('app.repaired', { count: rep.fixed_count }))
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    } finally {
      setViewBusy(false)
    }
  }

  const handleSaveSettings = async (settings: Settings, customAgents: CustomAgentConfig[]) => {
    try {
      await api.updateSettings(settings, customAgents)
      await refreshOverview()
      showToast(t('app.settingsSaved'))
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    }
  }

  const handleInstallMetaSkill = async () => {
    try {
      const res = await api.installMetaSkill([], true)
      await refreshOverview()
      showToast(
        res.linked_targets.length > 0
          ? t('app.metaLinked', { targets: res.linked_targets.join(', ') })
          : t('app.metaStore'),
      )
    } catch (err) {
      showToast(err instanceof Error ? err.message : String(err), 'error')
    }
  }

  const handleCycleTheme = () => {
    const order: ThemePreference[] = ['system', 'light', 'dark']
    setTheme(order[(order.indexOf(theme) + 1) % order.length])
  }

  const listPaneTitle = useMemo(() => {
    if (!snapshot) return t('palette.skills')
    if (section.kind === 'agent') {
      return snapshot.agents.find((a) => a.id === section.agentId)?.display_name ?? section.agentId
    }
    if (section.kind === 'workspaces' && section.workspacePath) {
      return (
        snapshot.workspaces.find((w) => w.path === section.workspacePath)?.name ?? t('scat.workspace')
      )
    }
    return t('rail.allSkills')
  }, [snapshot, section, t])

  if (!snapshot) {
    return (
      <div
        className="flex h-full w-full items-center justify-center p-6"
        style={{ backgroundColor: 'var(--bg-canvas)' }}
      >
        <div className="text-center">
          <p className="text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
            {loadError ? t('app.loadError') : t('app.loading')}
          </p>
          {loadError && (
            <p className="mt-1 text-[13px]" style={{ color: 'var(--status-err)' }}>
              {loadError}
            </p>
          )}
        </div>
      </div>
    )
  }

  const doctorActionableCount = snapshot.doctor.error_count + snapshot.doctor.warning_count

  return (
    <div
      data-file-drop-target
      onDragOver={(e) => {
        e.preventDefault()
        setDropActive(true)
      }}
      onDragLeave={() => setDropActive(false)}
      onDrop={(e) => {
        e.preventDefault()
        setDropActive(false)
        // Native Wails v3 paths arrive via skilldeck:files-dropped event.
        // In web fallback mode, open install dialog if text/URL was dropped.
        const text = e.dataTransfer?.getData('text/plain')?.trim()
        if (text && !isWailsDesktop()) {
          setInstallInitialSource(text)
          setInstallOpen(true)
        }
      }}
      className="relative flex h-full w-full overflow-hidden"
      style={{ backgroundColor: 'var(--bg-canvas)' }}
    >
      {/* Drag-and-drop highlight frame */}
      {dropActive && (
        <div
          className="pointer-events-none fixed inset-2 z-50 flex items-center justify-center rounded-lg border-2 border-dashed"
          style={{
            borderColor: 'var(--accent)',
            backgroundColor: 'var(--accent-soft)',
          }}
        >
          <div
            className="rounded-md border px-4 py-2 text-[14px] font-medium"
            style={{
              backgroundColor: 'var(--bg-elevated)',
              borderColor: 'var(--accent)',
              color: 'var(--text-primary)',
            }}
          >
            {t('app.drop')}
          </div>
        </div>
      )}

      {/* Pane 1: Left Rail */}
      <LeftRail
        section={section}
        onSelect={setSection}
        totalSkills={snapshot.skills.length}
        agents={snapshot.agents}
        workspaces={snapshot.workspaces}
        scatteredCount={snapshot.scan.unmanaged.length}
        doctorIssueCount={doctorActionableCount}
        doctorErrorCount={snapshot.doctor.error_count}
        onOpenCommandPalette={() => setPaletteOpen(true)}
        onOpenInstall={() => {
          setInstallInitialSource('')
          setInstallOpen(true)
        }}
        onOpenScaffold={() => setScaffoldOpen(true)}
        isMacDesktop={isWailsDesktop() && snapshot.platform === 'darwin'}
        updateAvailable={updateAvailable}
        />

      {/* Pane 2 + Pane 3 (or dedicated view) */}
      {isThreePaneSkillView && (
        <>
          <SkillListPane
            title={listPaneTitle}
            skills={filteredSkills}
            agents={snapshot.agents}
            selectedSkillId={selectedSkillId}
            searchQuery={searchQuery}
            onSearchChange={setSearchQuery}
            sourceFilter={sourceFilter}
            onSourceFilterChange={setSourceFilter}
            onSelectSkill={setSelectedSkillId}
            onToggleAgent={handleListPillToggle}
            busyKeys={busyKeys}
            onOpenInstall={() => {
              setInstallInitialSource('')
              setInstallOpen(true)
            }}
            onOpenScaffold={() => setScaffoldOpen(true)}
            searchInputRef={searchInputRef}
            onNavigate={setSection}
            pipeline={
              section.kind === 'all'
                ? {
                    scattered: snapshot.scan.unmanaged.length,
                    managed: snapshot.skills.length,
                    linked: snapshot.skills.reduce((n, sk) => n + sk.projections.length, 0),
                    doctor: doctorActionableCount,
                  }
                : undefined
            }
          />
          {filteredSkills.length > 0 && (
          <SkillDetailPane
            detail={detail}
            loading={detailLoading}
            agents={snapshot.agents}
            workspaces={snapshot.workspaces}
            busyKeys={busyKeys}
            onToggleAgent={handleToggleAgent}
            onToggleWorkspace={handleToggleWorkspace}
            onUpdateSkill={handleUpdateSkill}
            onRemoveSkill={handleRemoveSkill}
            onOpenEditor={(p) =>
              void api.openInEditor(p).catch((e) => showToast(String(e), 'error'))
            }
            onRevealFinder={(p) =>
              void api.revealInFileManager(p).catch((e) => showToast(String(e), 'error'))
            }
            onToast={showToast}
          />
          )}
        </>
      )}

      {section.kind === 'scattered' && (
        <ScatteredView
          scan={snapshot.scan}
          agents={snapshot.agents}
          busy={viewBusy}
          onRescan={async () => {
            setViewBusy(true)
            try {
              await api.scanScattered()
              await refreshOverview()
              showToast(t('app.scanDone'))
            } finally {
              setViewBusy(false)
            }
          }}
          onAdopt={handleAdopt}
          onTrack={handleTrack}
          onAdoptAll={handleAdoptAll}
          onMerge={(skill, force) => void handleMerge(skill.path, force)}
        />
      )}

      {section.kind === 'doctor' && (
        <DoctorView
          report={snapshot.doctor}
          busy={viewBusy}
          onRecheck={async () => {
            setViewBusy(true)
            try {
              await refreshOverview()
              showToast(t('app.healthRefreshed'))
            } finally {
              setViewBusy(false)
            }
          }}
          onFixAll={() => void handleDoctorFix('')}
          onFixOne={(id) => void handleDoctorFix(id)}
          onMerge={(path, force) => void handleMerge(path, force)}
        />
      )}

      {section.kind === 'workspaces' && !section.workspacePath && (
        <WorkspacesView
          workspaces={snapshot.workspaces}
          onAddWorkspace={async (path, name) => {
            try {
              await api.addWorkspace(path, name)
              await refreshOverview()
              showToast(t('app.wsAdded'))
            } catch (err) {
              showToast(err instanceof Error ? err.message : String(err), 'error')
            }
          }}
          onRemoveWorkspace={async (path) => {
            try {
              await api.removeWorkspace(path)
              await refreshOverview()
              showToast(t('app.wsRemoved'))
            } catch (err) {
              showToast(err instanceof Error ? err.message : String(err), 'error')
            }
          }}
          onInspectWorkspace={(path) => setSection({ kind: 'workspaces', workspacePath: path })}
          onReveal={(p) =>
            void api.revealInFileManager(p).catch((e) => showToast(String(e), 'error'))
          }
        />
      )}

      {section.kind === 'settings' && (
        <SettingsView
          settingsView={snapshot.settings}
          theme={theme}
          onThemeChange={setTheme}
          onSave={handleSaveSettings}
          onInstallMetaSkill={handleInstallMetaSkill}
          onReveal={(p) =>
            void api.revealInFileManager(p).catch((e) => showToast(String(e), 'error'))
          }
        />
      )}

      {/* Focused Keyboard-First Dialogs */}
      <CommandPalette
        open={paletteOpen}
        onOpenChange={setPaletteOpen}
        skills={snapshot.skills}
        theme={theme}
        onSelectSkill={setSelectedSkillId}
        onNavigate={setSection}
        onOpenInstall={() => {
          setInstallInitialSource('')
          setInstallOpen(true)
        }}
        onOpenScaffold={() => setScaffoldOpen(true)}
        onRunDoctorFix={() => void handleDoctorFix('')}
        onRescan={() => void refreshOverview()}
        onCycleTheme={handleCycleTheme}
      />

      <InstallDialog
        open={installOpen}
        initialSource={installInitialSource}
        agents={snapshot.agents}
        onOpenChange={setInstallOpen}
        onInstalled={async (count) => {
          await refreshOverview()
          showToast(t('app.installed', { count }))
        }}
        onError={(msg) => showToast(msg, 'error')}
      />

      <ScaffoldDialog
        open={scaffoldOpen}
        agents={snapshot.agents}
        onOpenChange={setScaffoldOpen}
        onCreated={async (skillId) => {
          await refreshOverview()
          setSection({ kind: 'all' })
          setSelectedSkillId(skillId)
          showToast(t('app.created', { skill: skillId }))
        }}
      />

      {/* Non-intrusive toast feedback */}
      {toast && (
        <div
          role="status"
          className="fixed right-4 bottom-4 z-50 rounded-md border px-3.5 py-2 text-[13px] font-medium"
          style={{
            backgroundColor: 'var(--bg-elevated)',
            borderColor: toast.tone === 'error' ? 'var(--status-err)' : 'var(--border-strong)',
            color: toast.tone === 'error' ? 'var(--status-err)' : 'var(--text-primary)',
            boxShadow: 'var(--shadow-overlay)',
          }}
        >
          {toast.text}
        </div>
      )}
    </div>
  )
}

export default App
