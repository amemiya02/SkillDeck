import { useState } from 'react'
import { FolderOpen, Plus, Sparkles, Trash2 } from 'lucide-react'
import type {
  CustomAgentConfig,
  LinkMode,
  Settings,
  SettingsView as SettingsViewData,
  ThemePreference,
} from '@/lib/types'

interface SettingsViewProps {
  settingsView: SettingsViewData
  theme: ThemePreference
  onThemeChange: (next: ThemePreference) => void
  onSave: (settings: Settings, customAgents: CustomAgentConfig[]) => Promise<void>
  onInstallMetaSkill: () => Promise<void>
  onReveal: (path: string) => void
}

export function SettingsView({
  settingsView,
  theme,
  onThemeChange,
  onSave,
  onInstallMetaSkill,
  onReveal,
}: SettingsViewProps) {
  const [linkMode, setLinkMode] = useState<LinkMode>(settingsView.settings.default_link_mode || 'auto')
  const [scanPaths, setScanPaths] = useState<string[]>(settingsView.settings.custom_scan_paths || [])
  const [newScanPath, setNewScanPath] = useState('')
  const [customAgents, setCustomAgents] = useState<CustomAgentConfig[]>(
    settingsView.custom_agents || [],
  )
  const [newAgentId, setNewAgentId] = useState('')
  const [newAgentName, setNewAgentName] = useState('')
  const [newAgentGlobal, setNewAgentGlobal] = useState('')
  const [newAgentProject, setNewAgentProject] = useState('')
  const [saving, setSaving] = useState(false)
  const [installingMeta, setInstallingMeta] = useState(false)

  const persist = async (nextMode: LinkMode, nextPaths: string[], nextAgents: CustomAgentConfig[]) => {
    setSaving(true)
    try {
      await onSave(
        { default_link_mode: nextMode, custom_scan_paths: nextPaths },
        nextAgents,
      )
    } finally {
      setSaving(false)
    }
  }

  const handleLinkMode = (next: LinkMode) => {
    setLinkMode(next)
    void persist(next, scanPaths, customAgents)
  }

  const handleAddScanPath = () => {
    const trimmed = newScanPath.trim()
    if (!trimmed || scanPaths.includes(trimmed)) return
    const next = [...scanPaths, trimmed]
    setScanPaths(next)
    setNewScanPath('')
    void persist(linkMode, next, customAgents)
  }

  const handleRemoveScanPath = (target: string) => {
    const next = scanPaths.filter((p) => p !== target)
    setScanPaths(next)
    void persist(linkMode, next, customAgents)
  }

  const handleAddCustomAgent = (e: React.FormEvent) => {
    e.preventDefault()
    if (!newAgentId.trim() || !newAgentGlobal.trim()) return
    const next: CustomAgentConfig[] = [
      ...customAgents,
      {
        id: newAgentId.trim().toLowerCase(),
        display_name: newAgentName.trim() || newAgentId.trim(),
        global_dirs: [newAgentGlobal.trim()],
        project_rel_dirs: newAgentProject.trim() ? [newAgentProject.trim()] : [],
      },
    ]
    setCustomAgents(next)
    setNewAgentId('')
    setNewAgentName('')
    setNewAgentGlobal('')
    setNewAgentProject('')
    void persist(linkMode, scanPaths, next)
  }

  const handleRemoveCustomAgent = (id: string) => {
    const next = customAgents.filter((a) => a.id !== id)
    setCustomAgents(next)
    void persist(linkMode, scanPaths, next)
  }

  return (
    <main
      className="flex h-full min-w-0 flex-1 flex-col overflow-hidden"
      style={{ backgroundColor: 'var(--bg-surface)' }}
    >
      <header
        className="wails-drag shrink-0 border-b px-6 pt-4 pb-3.5"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <h1
          className="text-[18px] font-semibold tracking-[-0.02em]"
          style={{ color: 'var(--text-primary)' }}
        >
          Settings
        </h1>
        <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
          Appearance, canonical store configuration, agent adapters, and meta-skill bootstrap.
        </p>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        <div className="max-w-[680px] divide-y" style={{ borderColor: 'var(--border-subtle)' }}>
          {/* Appearance */}
          <section className="pb-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              Appearance
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              Follow operating system preference or pin light or dark surface contrast.
            </p>
            <div
              className="mt-3 inline-flex rounded-md border p-0.5"
              style={{
                backgroundColor: 'var(--bg-subtle)',
                borderColor: 'var(--border-subtle)',
              }}
            >
              {(['system', 'light', 'dark'] as const).map((opt) => {
                const active = theme === opt
                return (
                  <button
                    key={opt}
                    type="button"
                    onClick={() => onThemeChange(opt)}
                    className="rounded-[4px] px-3.5 py-1 text-[13px] font-medium capitalize transition-colors duration-150"
                    style={{
                      backgroundColor: active ? 'var(--bg-surface)' : 'transparent',
                      color: active ? 'var(--text-primary)' : 'var(--text-muted)',
                    }}
                  >
                    {opt}
                  </button>
                )
              })}
            </div>
          </section>

          {/* Default Link Mode */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              Projection link mode
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              Platform default is{' '}
              <code className="font-mono-code">{settingsView.platform_default_mode}</code>. Auto
              uses symlinks on Unix and unprivileged NTFS junctions on Windows, falling back to
              hash-tracked copies when needed.
            </p>
            <div
              className="mt-3 inline-flex rounded-md border p-0.5"
              style={{
                backgroundColor: 'var(--bg-subtle)',
                borderColor: 'var(--border-subtle)',
              }}
            >
              {(['auto', 'symlink', 'junction', 'copy'] as const).map((opt) => {
                const active = linkMode === opt
                return (
                  <button
                    key={opt}
                    type="button"
                    disabled={saving}
                    onClick={() => handleLinkMode(opt)}
                    className="rounded-[4px] px-3.5 py-1 text-[13px] font-medium capitalize transition-colors duration-150"
                    style={{
                      backgroundColor: active ? 'var(--bg-surface)' : 'transparent',
                      color: active ? 'var(--text-primary)' : 'var(--text-muted)',
                    }}
                  >
                    {opt}
                  </button>
                )
              })}
            </div>
          </section>

          {/* Meta-skill bootstrap */}
          <section className="py-5">
            <div className="flex items-start justify-between gap-4">
              <div>
                <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                  Agent bootstrapping meta-skill
                </h2>
                <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
                  Install the embedded <code className="font-mono-code">skill-manager</code> skill
                  so AI agents automatically prefer SkillX MCP tools and `sd` CLI over manual
                  symlinks.
                </p>
              </div>
              <button
                type="button"
                disabled={installingMeta}
                onClick={async () => {
                  setInstallingMeta(true)
                  try {
                    await onInstallMetaSkill()
                  } finally {
                    setInstallingMeta(false)
                  }
                }}
                className="inline-flex shrink-0 items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-white transition-colors duration-150 disabled:opacity-50"
                style={{ backgroundColor: 'var(--accent)' }}
              >
                <Sparkles className="h-3.5 w-3.5" />
                <span>{installingMeta ? 'Installing...' : 'Install to agents'}</span>
              </button>
            </div>
          </section>

          {/* Canonical store paths */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              Canonical store
            </h2>
            <div className="mt-3 space-y-2 text-[13px]">
              <PathLine
                label="Store directory"
                path={settingsView.store_dir}
                onReveal={() => onReveal(settingsView.store_dir)}
              />
              <PathLine
                label="Manifest file"
                path={settingsView.manifest_path}
                onReveal={() => onReveal(settingsView.manifest_path)}
              />
            </div>
          </section>

          {/* Custom scan paths */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              Custom scan paths
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              Additional local folders included when scanning for unmanaged skills.
            </p>
            <div className="mt-3 flex items-center gap-2">
              <input
                type="text"
                value={newScanPath}
                onChange={(e) => setNewScanPath(e.target.value)}
                placeholder="/path/to/extra/skills"
                className="font-mono-code flex-1 rounded-md border px-2.5 py-1.5 text-[13px]"
                style={{
                  backgroundColor: 'var(--bg-subtle)',
                  borderColor: 'var(--border-subtle)',
                  color: 'var(--text-primary)',
                }}
              />
              <button
                type="button"
                onClick={handleAddScanPath}
                className="inline-flex items-center gap-1 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150"
                style={{
                  backgroundColor: 'var(--bg-subtle)',
                  borderColor: 'var(--border-strong)',
                  color: 'var(--text-primary)',
                }}
              >
                <Plus className="h-3.5 w-3.5" />
                <span>Add</span>
              </button>
            </div>
            {scanPaths.length > 0 && (
              <ul className="mt-2.5 space-y-1.5">
                {scanPaths.map((p) => (
                  <li
                    key={p}
                    className="flex items-center justify-between gap-2 rounded-md border px-2.5 py-1.5"
                    style={{ borderColor: 'var(--border-subtle)' }}
                  >
                    <code className="font-mono-code truncate text-[13px]">{p}</code>
                    <button
                      type="button"
                      onClick={() => handleRemoveScanPath(p)}
                      style={{ color: 'var(--status-err)' }}
                      aria-label={`Remove ${p}`}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </section>

          {/* Custom agent adapters */}
          <section className="pt-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              Custom agent adapters
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              Register additional AI tools with their global and project-relative skill folders.
            </p>
            <form onSubmit={handleAddCustomAgent} className="mt-3 grid grid-cols-2 gap-2">
              <input
                type="text"
                value={newAgentId}
                onChange={(e) => setNewAgentId(e.target.value)}
                placeholder="Agent ID (e.g. windsurf)"
                className="rounded-md border px-2.5 py-1.5 text-[13px]"
                style={{
                  backgroundColor: 'var(--bg-subtle)',
                  borderColor: 'var(--border-subtle)',
                  color: 'var(--text-primary)',
                }}
              />
              <input
                type="text"
                value={newAgentName}
                onChange={(e) => setNewAgentName(e.target.value)}
                placeholder="Display name"
                className="rounded-md border px-2.5 py-1.5 text-[13px]"
                style={{
                  backgroundColor: 'var(--bg-subtle)',
                  borderColor: 'var(--border-subtle)',
                  color: 'var(--text-primary)',
                }}
              />
              <input
                type="text"
                value={newAgentGlobal}
                onChange={(e) => setNewAgentGlobal(e.target.value)}
                placeholder="Global dir (e.g. ~/.windsurf/skills)"
                className="font-mono-code rounded-md border px-2.5 py-1.5 text-[13px]"
                style={{
                  backgroundColor: 'var(--bg-subtle)',
                  borderColor: 'var(--border-subtle)',
                  color: 'var(--text-primary)',
                }}
              />
              <div className="flex gap-2">
                <input
                  type="text"
                  value={newAgentProject}
                  onChange={(e) => setNewAgentProject(e.target.value)}
                  placeholder="Project dir (.windsurf/skills)"
                  className="font-mono-code flex-1 rounded-md border px-2.5 py-1.5 text-[13px]"
                  style={{
                    backgroundColor: 'var(--bg-subtle)',
                    borderColor: 'var(--border-subtle)',
                    color: 'var(--text-primary)',
                  }}
                />
                <button
                  type="submit"
                  className="rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150"
                  style={{
                    backgroundColor: 'var(--bg-subtle)',
                    borderColor: 'var(--border-strong)',
                    color: 'var(--text-primary)',
                  }}
                >
                  Add
                </button>
              </div>
            </form>

            {customAgents.length > 0 && (
              <ul className="mt-3 space-y-1.5">
                {customAgents.map((a) => (
                  <li
                    key={a.id}
                    className="flex items-center justify-between gap-2 rounded-md border px-3 py-2"
                    style={{ borderColor: 'var(--border-subtle)' }}
                  >
                    <div className="min-w-0">
                      <div className="text-[13px] font-medium" style={{ color: 'var(--text-primary)' }}>
                        {a.display_name} ({a.id})
                      </div>
                      <div
                        className="font-mono-code truncate text-[13px]"
                        style={{ color: 'var(--text-muted)' }}
                      >
                        {a.global_dirs.join(', ')}
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => handleRemoveCustomAgent(a.id)}
                      style={{ color: 'var(--status-err)' }}
                      aria-label={`Remove ${a.id}`}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      </div>
    </main>
  )
}

function PathLine({
  label,
  path,
  onReveal,
}: {
  label: string
  path: string
  onReveal: () => void
}) {
  return (
    <div
      className="flex items-center justify-between gap-3 rounded-md border px-3 py-2"
      style={{ backgroundColor: 'var(--bg-canvas)', borderColor: 'var(--border-subtle)' }}
    >
      <div className="min-w-0">
        <div className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
          {label}
        </div>
        <div
          className="font-mono-code truncate text-[13px]"
          style={{ color: 'var(--text-primary)' }}
          title={path}
        >
          {path}
        </div>
      </div>
      <button
        type="button"
        onClick={onReveal}
        className="inline-flex shrink-0 items-center gap-1 rounded border px-2 py-1 text-[13px] font-medium transition-colors duration-150"
        style={{
          backgroundColor: 'var(--bg-surface)',
          borderColor: 'var(--border-strong)',
          color: 'var(--text-primary)',
        }}
      >
        <FolderOpen className="h-3.5 w-3.5" />
        <span>Reveal</span>
      </button>
    </div>
  )
}
