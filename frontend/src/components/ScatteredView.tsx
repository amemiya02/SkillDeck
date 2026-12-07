import { AlertTriangle, CheckCircle2, FolderGit2, FolderInput, Link2, RefreshCw } from 'lucide-react'
import { useMemo, useState } from 'react'
import { AgentMark } from '@/lib/agents'
import { displayPath } from '@/lib/paths'
import { useT } from '@/lib/i18n'
import type { AgentView, DiscoveredSkill, ScanResult } from '@/lib/types'

interface ScatteredViewProps {
  scan: ScanResult
  agents: AgentView[]
  busy: boolean
  onRescan: () => void
  onAdopt: (skill: DiscoveredSkill, allowRename?: boolean) => void
  onTrack: (skill: DiscoveredSkill, allowRename?: boolean) => void
  onAdoptAll: () => void
  /** Replace a copy of a managed skill with a link; force keeps the library version when they differ. */
  onMerge: (skill: DiscoveredSkill, force: boolean) => void
}

export function ScatteredView({
  scan,
  agents,
  busy,
  onRescan,
  onAdopt,
  onTrack,
  onAdoptAll,
  onMerge,
}: ScatteredViewProps) {
  const { t } = useT()
  // "Adopt all safe" adopts new skills and merges byte-identical duplicates; differing copies wait.
  const adoptableCount = scan.unmanaged.filter((u) => !u.is_link && (!u.has_conflict || u.duplicate)).length
  const [agentFilter, setAgentFilter] = useState<string | 'all'>('all')
  const nameOf = (id?: string) => agents.find((a) => a.id === id)?.display_name ?? id ?? t('scat.workspace')

  // Agent key: counts of scattered skills per agent (workspace/custom finds grouped under "other").
  const groups = useMemo(() => {
    const counts = new Map<string, number>()
    for (const u of scan.unmanaged) {
      const k = u.agent_id || 'other'
      counts.set(k, (counts.get(k) ?? 0) + 1)
    }
    return [...counts.entries()].sort((a, b) => b[1] - a[1])
  }, [scan.unmanaged])
  const visible =
    agentFilter === 'all'
      ? scan.unmanaged
      : scan.unmanaged.filter((u) => (u.agent_id || 'other') === agentFilter)

  return (
    <main
      className="flex h-full min-w-0 flex-1 flex-col overflow-hidden"
      style={{ backgroundColor: 'var(--bg-surface)' }}
    >
      <header
        className="wails-drag flex shrink-0 items-center justify-between gap-4 min-h-[52px] border-b px-6 py-2.5"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <div>
          <h1
            className="text-[18px] font-semibold tracking-[-0.02em]"
            style={{ color: 'var(--text-primary)' }}
          >
            {t('scat.title')}
          </h1>
          <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
            {t('scat.subtitle')}
          </p>
        </div>

        <div className="wails-nodrag flex items-center gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={onRescan}
            className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
            style={{
              backgroundColor: 'var(--bg-subtle)',
              borderColor: 'var(--border-strong)',
              color: 'var(--text-primary)',
            }}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? 'animate-spin' : ''}`} />
            <span>{t('scat.rescan')}</span>
          </button>
          {adoptableCount > 0 && (
            <button
              type="button"
              disabled={busy}
              onClick={onAdoptAll}
              className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-[var(--on-accent)] transition-colors duration-150 disabled:opacity-50"
              style={{ backgroundColor: 'var(--accent)' }}
            >
              <FolderInput className="h-3.5 w-3.5" />
              <span>{t('scat.adoptAll', { count: adoptableCount })}</span>
            </button>
          )}
        </div>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        {scan.unmanaged.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 text-center">
            <CheckCircle2 className="h-7 w-7" style={{ color: 'var(--status-ok)' }} />
            <p className="mt-3 text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
              {t('scat.allManaged')}
            </p>
            <p className="mt-1 max-w-[42ch] text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('scat.scanned', { count: scan.scanned_roots.length })}
            </p>
          </div>
        ) : (
          <>
          <div className="mb-3 flex flex-wrap items-center gap-1.5" role="tablist" aria-label={t('scat.filterAgent')}>
            {[['all', scan.unmanaged.length] as [string, number], ...groups].map(([id, n]) => {
              const active = agentFilter === id
              return (
                <button
                  key={id}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => setAgentFilter(id)}
                  className="inline-flex h-7 items-center gap-1.5 rounded-[7px] border px-2 text-[12px] font-medium transition-colors duration-150"
                  style={{
                    backgroundColor: active ? 'var(--bg-selected)' : 'var(--bg-surface)',
                    borderColor: active ? 'var(--accent-border)' : 'var(--border-subtle)',
                    color: 'var(--text-primary)',
                  }}
                >
                  {id !== 'all' && id !== 'other' && <AgentMark id={id} displayName={nameOf(id)} size={18} />}
                  {id === 'all' ? t('list.all') : id === 'other' ? t('scat.other') : nameOf(id)}
                  <span className="tabular-nums" style={{ color: 'var(--text-muted)' }}>{n}</span>
                </button>
              )
            })}
          </div>
          <div className="divide-y border-y" style={{ borderColor: 'var(--border-subtle)' }}>
            {visible.map((skill) => (
              <div
                key={skill.path}
                className="flex items-center justify-between gap-3 py-2.5"
                style={{ borderColor: 'var(--border-subtle)' }}
              >
                {skill.agent_id ? (
                  <AgentMark id={skill.agent_id} displayName={nameOf(skill.agent_id)} size={24} />
                ) : (
                  <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[5px]" style={{ backgroundColor: 'var(--bg-subtle)', color: 'var(--text-muted)' }}>
                    <FolderGit2 className="h-3.5 w-3.5" />
                  </span>
                )}
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className="text-[14px] font-medium"
                      style={{ color: 'var(--text-primary)' }}
                    >
                      {skill.name}
                    </span>
                    <span className="text-[12px]" style={{ color: 'var(--text-muted)' }}>
                      {skill.agent_id ? nameOf(skill.agent_id) : t(`scope.${skill.scope}`)}
                    </span>
                    {skill.has_conflict && (
                      <span
                        className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[13px] font-medium"
                        style={{
                          backgroundColor: 'var(--status-warn-bg)',
                          color: 'var(--status-warn)',
                        }}
                      >
                        <AlertTriangle className="h-3.5 w-3.5" />
                        <span>
                          {t(skill.duplicate ? 'scat.duplicateOf' : 'scat.differsFrom', {
                            skill: skill.conflict_with_skill ?? '',
                          })}
                        </span>
                      </span>
                    )}
                    {skill.is_link && (
                      <span
                        className="rounded px-1.5 py-0.5 text-[13px] font-medium"
                        style={{
                          backgroundColor: 'var(--bg-subtle)',
                          color: 'var(--text-secondary)',
                        }}
                      >
                        {t('scat.existingLink')}
                      </span>
                    )}
                  </div>
                  {skill.description && (
                    <p className="mt-0.5 line-clamp-1 text-[12px]" style={{ color: 'var(--text-secondary)' }}>
                      {skill.description}
                    </p>
                  )}
                  <div
                    className="font-mono-code mt-0.5 truncate text-[11px]"
                    style={{ color: 'var(--text-muted)' }}
                    title={skill.path}
                  >
                    {displayPath(skill.path)}
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-2">
                  {!skill.is_link && skill.has_conflict && (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => onMerge(skill, !skill.duplicate)}
                      title={
                        t(skill.duplicate ? 'scat.replaceHint' : 'scat.useLibraryHint')
                      }
                      className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-[var(--on-accent)] transition-colors duration-150 disabled:opacity-50"
                      style={{ backgroundColor: 'var(--accent)' }}
                    >
                      <Link2 className="h-3.5 w-3.5" />
                      <span>{skill.duplicate ? t('scat.replaceWithLink') : t('doctor.useLibrary')}</span>
                    </button>
                  )}
                  {!skill.is_link && !skill.duplicate && (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => onAdopt(skill, skill.has_conflict)}
                      title={t('scat.adoptHint')}
                      className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50 ${skill.has_conflict ? 'border' : 'text-[var(--on-accent)]'}`}
                      style={
                        skill.has_conflict
                          ? { backgroundColor: 'var(--bg-subtle)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }
                          : { backgroundColor: 'var(--accent)' }
                      }
                    >
                      <FolderInput className="h-3.5 w-3.5" />
                      <span>{skill.has_conflict ? t('scat.adoptNewId') : t('scat.adopt')}</span>
                    </button>
                  )}
                  {!skill.duplicate && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => onTrack(skill, skill.has_conflict)}
                    title={t('scat.trackHint')}
                    className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
                    style={{
                      backgroundColor: 'var(--bg-subtle)',
                      borderColor: 'var(--border-strong)',
                      color: 'var(--text-primary)',
                    }}
                  >
                    <FolderGit2 className="h-3.5 w-3.5" />
                    <span>{t('scat.track')}</span>
                  </button>
                  )}
                </div>
              </div>
            ))}
          </div>
          </>
        )}
      </div>
    </main>
  )
}
