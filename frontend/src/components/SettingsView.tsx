import { useState } from 'react'
import { UpdateSection } from './UpdateSection'
import { useT, type LocalePreference } from '@/lib/i18n'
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
  const { t, preference, setLocale } = useT()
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
        className="wails-drag shrink-0 min-h-[52px] border-b px-6 py-2.5"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <h1
          className="text-[18px] font-semibold tracking-[-0.02em]"
          style={{ color: 'var(--text-primary)' }}
        >
          {t('rail.settings')}
        </h1>
        <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
          {t('set.subtitle')}
        </p>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        <div className="max-w-[680px] divide-y" style={{ borderColor: 'var(--border-subtle)' }}>
          <UpdateSection />

          {/* Appearance */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('set.appearance')}
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('set.appearanceHint')}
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
                    {t(`theme.${opt}`)}
                  </button>
                )
              })}
            </div>
          </section>

          {/* Language */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('set.language')}
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('set.languageHint')}
            </p>
            <div
              className="mt-3 inline-flex rounded-md border p-0.5"
              style={{
                backgroundColor: 'var(--bg-subtle)',
                borderColor: 'var(--border-subtle)',
              }}
            >
              {(
                [
                  ['system', t('theme.system')],
                  ['en', 'English'],
                  ['zh-CN', '简体中文'],
                ] as Array<[LocalePreference, string]>
              ).map(([opt, label]) => {
                const active = preference === opt
                return (
                  <button
                    key={opt}
                    type="button"
                    onClick={() => setLocale(opt)}
                    className="rounded-[4px] px-3.5 py-1 text-[13px] font-medium capitalize transition-colors duration-150"
                    style={{
                      backgroundColor: active ? 'var(--bg-surface)' : 'transparent',
                      color: active ? 'var(--text-primary)' : 'var(--text-muted)',
                    }}
                  >
                    {label}
                  </button>
                )
              })}
            </div>
          </section>

          {/* Default Link Mode */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('set.linkMode')}
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('set.linkModeHint', { mode: settingsView.platform_default_mode })}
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
                    {t(`link.${opt}`)}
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
                  {t('set.meta')}
                </h2>
                <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
                  {t('set.metaHint')}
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
                className="inline-flex shrink-0 items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-[var(--on-accent)] transition-colors duration-150 disabled:opacity-50"
                style={{ backgroundColor: 'var(--accent)' }}
              >
                <Sparkles className="h-3.5 w-3.5" />
                <span>{installingMeta ? t('inst.installing') : t('set.metaInstall')}</span>
              </button>
            </div>
          </section>

          {/* Canonical store paths */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('set.store')}
            </h2>
            <div className="mt-3 space-y-2 text-[13px]">
              <PathLine
                label={t('set.storeDir')}
                path={settingsView.store_dir}
                onReveal={() => onReveal(settingsView.store_dir)}
              />
              <PathLine
                label={t('set.manifest')}
                path={settingsView.manifest_path}
                onReveal={() => onReveal(settingsView.manifest_path)}
              />
            </div>
          </section>

          {/* Custom scan paths */}
          <section className="py-5">
            <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
              {t('set.scanPaths')}
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('set.scanPathsHint')}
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
                <span>{t('set.add')}</span>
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
                      aria-label={t('set.remove', { name: p })}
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
              {t('set.adapters')}
            </h2>
            <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('set.adaptersHint')}
            </p>
            <form onSubmit={handleAddCustomAgent} className="mt-3 grid grid-cols-2 gap-2">
              <input
                type="text"
                value={newAgentId}
                onChange={(e) => setNewAgentId(e.target.value)}
                placeholder={t('set.agentId')}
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
                placeholder={t('set.displayName')}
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
                placeholder={t('set.globalDir')}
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
                  placeholder={t('set.projectDir')}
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
                  {t('set.add')}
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
                      aria-label={t('set.remove', { name: a.id })}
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
  const { t } = useT()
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
        <span>{t('set.reveal')}</span>
      </button>
    </div>
  )
}
