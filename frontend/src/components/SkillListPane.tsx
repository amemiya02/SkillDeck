import { useRef, useEffect } from 'react'
import {
  AlertTriangle,
  ChevronRight,
  FolderGit2,
  FolderInput,
  GitBranch,
  Plus,
  Search,
  Sparkles,
  X,
} from 'lucide-react'
import { AgentMark, BUILTIN_AGENT_ORDER, agentHue } from '@/lib/agents'
import { useT, type Locale, type TFunction } from '@/lib/i18n'
import type { AgentView, NavSection, ProjectionView, SkillView, SourceType } from '@/lib/types'

interface SkillListPaneProps {
  title: string
  skills: SkillView[]
  agents: AgentView[]
  selectedSkillId: string | null
  searchQuery: string
  onSearchChange: (q: string) => void
  sourceFilter: SourceType | 'all'
  onSourceFilterChange: (f: SourceType | 'all') => void
  onSelectSkill: (id: string) => void
  onToggleAgent: (skill: SkillView, agent: AgentView) => void
  busyKeys: Set<string>
  onOpenInstall: () => void
  onOpenScaffold: () => void
  searchInputRef: React.RefObject<HTMLInputElement | null>
  /** Scattered → managed → linked → doctor counts; shown above the table in the All view. */
  pipeline?: { scattered: number; managed: number; linked: number; doctor: number }
  onNavigate: (next: NavSection) => void
}

function SourceIcon({ type }: { type: SourceType }) {
  const { t } = useT()
  const props = { className: 'h-3.5 w-3.5 shrink-0', style: { color: 'var(--text-muted)' } }
  switch (type) {
    case 'git':
      return <GitBranch {...props} aria-label={t('list.srcGit')} />
    case 'local-adopted':
      return <FolderInput {...props} aria-label={t('list.srcAdopted')} />
    case 'local-tracked':
      return <FolderGit2 {...props} aria-label={t('list.srcTracked')} />
    case 'scaffolded':
      return <Sparkles {...props} aria-label={t('list.srcCreated')} />
  }
}

function relativeTime(iso: string, t: TFunction, locale: Locale): string {
  const ts = Date.parse(iso)
  if (Number.isNaN(ts)) return ''
  const mins = Math.round((Date.now() - ts) / 60000)
  if (mins < 1) return t('time.justNow')
  if (mins < 60) return t('time.mins', { n: mins })
  const hours = Math.round(mins / 60)
  if (hours < 24) return t('time.hours', { n: hours })
  const days = Math.round(hours / 24)
  if (days === 1) return t('time.yesterday')
  if (days < 7) return t('time.days', { n: days })
  if (days < 60) return t('time.weeks', { n: Math.round(days / 7) })
  return new Date(ts).toLocaleDateString(locale)
}

function projectionHealth(p?: ProjectionView): 'ok' | 'warn' | 'error' | null {
  if (!p) return null
  if (p.status === 'ok') return 'ok'
  return p.status === 'drift' ? 'warn' : 'error'
}

const SOURCE_FILTERS: SourceType[] = ['git', 'local-adopted', 'local-tracked', 'scaffolded']

export function SkillListPane({
  title,
  skills,
  agents,
  selectedSkillId,
  searchQuery,
  onSearchChange,
  sourceFilter,
  onSourceFilterChange,
  onSelectSkill,
  onToggleAgent,
  busyKeys,
  onOpenInstall,
  onOpenScaffold,
  searchInputRef,
  pipeline,
  onNavigate,
}: SkillListPaneProps) {
  const { t, locale } = useT()
  const listRef = useRef<HTMLDivElement>(null)

  // Keep the selected row visible during keyboard j/k navigation.
  useEffect(() => {
    if (!selectedSkillId || !listRef.current) return
    const activeEl = listRef.current.querySelector<HTMLElement>(
      `[data-skill-id="${CSS.escape(selectedSkillId)}"]`,
    )
    activeEl?.scrollIntoView({ block: 'nearest' })
  }, [selectedSkillId])

  // Band columns: built-in agents in fixed order, then custom agents.
  const bandAgents = [...agents].sort((a, b) => {
    const ia = BUILTIN_AGENT_ORDER.indexOf(a.id)
    const ib = BUILTIN_AGENT_ORDER.indexOf(b.id)
    return (ia === -1 ? 99 : ia) - (ib === -1 ? 99 : ib)
  })

  return (
    <section
      className="flex h-full min-w-0 flex-1 flex-col"
      style={{ backgroundColor: 'var(--bg-canvas)' }}
      aria-label={t('list.ariaList')}
    >
      {/* Toolbar: shares the 52px titlebar line with the sidebar and inspector */}
      <div
        className="wails-drag flex h-[52px] shrink-0 items-center gap-3 border-b px-5"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <h1 className="truncate text-[15px] font-semibold" style={{ color: 'var(--text-primary)' }}>
          {title}
        </h1>
        <span className="tabular-nums text-[13px]" style={{ color: 'var(--text-muted)' }}>
          {skills.length}
        </span>

        <div
          className="wails-nodrag ml-3 hidden rounded-[7px] p-0.5 lg:inline-flex"
          style={{ backgroundColor: 'var(--bg-subtle)' }}
          role="tablist"
          aria-label={t('list.filterBySource')}
        >
          {(['all', ...SOURCE_FILTERS] as const).map((value) => {
            const active = sourceFilter === value
            return (
              <button
                key={value}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => onSourceFilterChange(value)}
                className="h-6 rounded-[5px] px-2.5 text-[12px] font-medium transition-colors duration-150"
                style={{
                  backgroundColor: active ? 'var(--bg-surface)' : 'transparent',
                  color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                  boxShadow: active ? '0 1px 2px rgba(22,25,28,0.10)' : 'none',
                }}
              >
                {value === 'all' ? t('list.all') : t(`source.${value}`)}
              </button>
            )
          })}
        </div>

        <div className="wails-nodrag relative ml-auto w-[240px] min-w-[140px]">
          <Search
            className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2"
            style={{ color: 'var(--text-muted)' }}
          />
          <input
            ref={searchInputRef}
            type="text"
            value={searchQuery}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder={t('list.filterPlaceholder')}
            aria-label={t('list.filterAria')}
            className="h-7 w-full rounded-[7px] border pr-7 pl-8 text-[13px] transition-colors duration-150 focus:outline-none focus:border-[var(--accent)]"
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderColor: 'var(--border-strong)',
              color: 'var(--text-primary)',
            }}
          />
          {searchQuery ? (
            <button
              type="button"
              onClick={() => onSearchChange('')}
              aria-label={t('list.clearFilter')}
              className="absolute top-1/2 right-1.5 -translate-y-1/2 rounded p-0.5"
              style={{ color: 'var(--text-muted)' }}
            >
              <X className="h-3.5 w-3.5" />
            </button>
          ) : (
            <kbd
              className="font-mono-code pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-[11px]"
              style={{ color: 'var(--text-muted)' }}
            >
              /
            </kbd>
          )}
        </div>
        <button
          type="button"
          onClick={onOpenInstall}
          className="wails-nodrag inline-flex h-7 shrink-0 items-center gap-1.5 rounded-[7px] px-3 text-[12px] font-medium transition-colors duration-150 hover:opacity-90"
          style={{ backgroundColor: 'var(--text-primary)', color: 'var(--bg-canvas)' }}
        >
          <Plus className="h-3.5 w-3.5" />
          {t('list.install')}
        </button>
      </div>

      {/* Pipeline: scattered → managed → linked, plus repairs */}
      {pipeline && (
        <nav
          aria-label={t('list.pipeline')}
          className="mx-5 mt-4 mb-2 flex shrink-0 items-stretch overflow-hidden rounded-[10px] border"
          style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
        >
          <PipelineStage
            value={pipeline.scattered}
            label={t('list.pipeScattered')}
            hint={t('list.pipeScatteredHint')}
            tone={pipeline.scattered > 0 ? 'warn' : undefined}
            onClick={() => onNavigate({ kind: 'scattered' })}
          />
          <PipelineArrow />
          <PipelineStage value={pipeline.managed} label={t('list.pipeManaged')} hint={t('list.pipeManagedHint')} />
          <PipelineArrow />
          <PipelineStage value={pipeline.linked} label={t('list.pipeLinked')} hint={t('list.pipeLinkedHint')} />
          <div className="w-px" style={{ backgroundColor: 'var(--border-subtle)' }} />
          <PipelineStage
            value={pipeline.doctor}
            label={pipeline.doctor > 0 ? t('list.pipeRepair') : t('list.pipeHealthy')}
            hint={t('list.pipeDoctorHint')}
            tone={pipeline.doctor > 0 ? 'error' : 'ok'}
            onClick={() => onNavigate({ kind: 'doctor' })}
          />
        </nav>
      )}

      {skills.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center px-8 text-center">
          <p className="text-[15px] font-semibold" style={{ color: 'var(--text-primary)' }}>
            {searchQuery ? t('list.noMatch') : t('list.emptyTitle')}
          </p>
          <p className="mt-1.5 max-w-[46ch] text-[13px]" style={{ color: 'var(--text-secondary)' }}>
            {searchQuery
              ? t('list.noMatchHint')
              : pipeline && pipeline.scattered > 0
                ? t('list.emptyScattered', { count: pipeline.scattered })
                : t('list.emptyHint')}
          </p>
          {!searchQuery && (
            <div className="mt-4 flex items-center gap-2">
              {pipeline && pipeline.scattered > 0 && (
                <button
                  type="button"
                  onClick={() => onNavigate({ kind: 'scattered' })}
                  className="inline-flex h-8 items-center rounded-[7px] px-3.5 text-[13px] font-medium"
                  style={{ backgroundColor: 'var(--accent)', color: 'var(--on-accent)' }}
                >
                  {t('list.reviewScattered', { count: pipeline.scattered })}
                </button>
              )}
              <button
                type="button"
                onClick={onOpenInstall}
                className="inline-flex h-8 items-center rounded-[7px] border px-3.5 text-[13px] font-medium"
                style={{ borderColor: 'var(--border-strong)', color: 'var(--text-primary)', backgroundColor: 'var(--bg-surface)' }}
              >
                {t('list.installSkill')}
              </button>
              <button
                type="button"
                onClick={onOpenScaffold}
                className="inline-flex h-8 items-center rounded-[7px] border px-3.5 text-[13px] font-medium"
                style={{ borderColor: 'var(--border-strong)', color: 'var(--text-primary)', backgroundColor: 'var(--bg-surface)' }}
              >
                {t('list.createNew')}
              </button>
            </div>
          )}
        </div>
      ) : (
        <div ref={listRef} className="min-h-0 flex-1 overflow-y-auto px-5 pb-4" role="grid" aria-label={t('list.ariaSkills')}>
          <div
            role="row"
            className="sticky top-0 z-[1] grid grid-cols-[minmax(0,1fr)_84px_auto] items-center gap-4 border-b px-3 pt-2 pb-2 text-[11px] font-semibold xl:grid-cols-[minmax(0,1fr)_84px_auto_76px]"
            style={{ backgroundColor: 'var(--bg-canvas)', borderColor: 'var(--border-subtle)', color: 'var(--text-muted)' }}
          >
            <span role="columnheader">{t('list.colSkill')}</span>
            <span role="columnheader">{t('list.colSource')}</span>
            <span role="columnheader" className="flex gap-[3px]">
              {bandAgents.map((a) => (
                <span key={a.id} className="flex w-[22px] justify-center" title={a.display_name}>
                  <AgentMark id={a.id} displayName={a.display_name} size={18} />
                </span>
              ))}
            </span>
            <span role="columnheader" className="hidden text-right xl:block">{t('list.colUpdated')}</span>
          </div>

          {skills.map((skill) => {
            const selected = skill.id === selectedSkillId
            const projByAgent = new Map(
              skill.projections.filter((p) => p.target_type === 'agent').map((p) => [p.target_id, p]),
            )
            return (
              <div
                key={skill.id}
                data-skill-id={skill.id}
                role="row"
                aria-selected={selected}
                tabIndex={0}
                onClick={() => onSelectSkill(skill.id)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault()
                    onSelectSkill(skill.id)
                  }
                }}
                className={`grid h-11 cursor-default grid-cols-[minmax(0,1fr)_84px_auto] items-center gap-4 rounded-md px-3 transition-colors duration-100 xl:grid-cols-[minmax(0,1fr)_84px_auto_76px] ${
                  selected ? '' : 'hover:bg-[var(--bg-hover)]'
                }`}
                style={{ backgroundColor: selected ? 'var(--bg-selected)' : 'transparent' }}
              >
                <div className="flex min-w-0 items-baseline gap-2">
                  <span className="max-w-[70%] shrink-0 truncate text-[13px] font-semibold" style={{ color: 'var(--text-primary)' }}>
                    {skill.name || skill.id}
                  </span>
                  {!skill.healthy && (
                    <AlertTriangle
                      className="h-3.5 w-3.5 shrink-0 self-center"
                      aria-label={t('list.issueCounts', { errors: skill.error_count, warnings: skill.warning_count })}
                      style={{ color: skill.error_count > 0 ? 'var(--status-err)' : 'var(--status-warn)' }}
                    />
                  )}
                  <span className="truncate text-[12px]" style={{ color: 'var(--text-muted)' }}>
                    {skill.description}
                  </span>
                </div>

                <span className="flex items-center gap-1.5 text-[12px]" style={{ color: 'var(--text-secondary)' }}>
                  <SourceIcon type={skill.source_type} />
                  {t(`source.${skill.source_type}`)}
                </span>

                {/* Signature: the projection band. One segment per agent, in that agent's hue. */}
                <div className="flex gap-[3px]" role="gridcell" aria-label={t('list.linkedInto')}>
                  {bandAgents.map((agent) => {
                    const proj = projByAgent.get(agent.id)
                    const health = projectionHealth(proj)
                    const busy = busyKeys.has(`${skill.id}:${agent.id}`)
                    const hue = agentHue(agent.id)
                    return (
                      <button
                        key={agent.id}
                        type="button"
                        disabled={busy}
                        onClick={(e) => {
                          e.stopPropagation()
                          onToggleAgent(skill, agent)
                        }}
                        title={
                          proj
                            ? health !== 'ok'
                              ? t('list.bandOnWarn', { agent: agent.display_name, mode: proj.mode, status: t(`status.${proj.status}`) })
                              : t('list.bandOn', { agent: agent.display_name, mode: proj.mode })
                            : t('list.bandOff', { agent: agent.display_name })
                        }
                        aria-label={t(proj ? 'list.unlinkFrom' : 'list.linkInto', { agent: agent.display_name })}
                        aria-pressed={Boolean(proj)}
                        className="group flex h-6 w-[22px] items-center disabled:cursor-wait"
                      >
                        <span
                          className={`block h-2 w-full rounded-[2px] transition-[background-color,opacity] duration-150 ${busy ? 'animate-pulse' : ''} ${proj ? '' : 'group-hover:opacity-100'}`}
                          style={{
                            backgroundColor: proj ? hue : 'var(--band-off)',
                            backgroundImage:
                              health === 'warn' || health === 'error'
                                ? `repeating-linear-gradient(135deg, transparent 0 2px, ${health === 'error' ? 'var(--status-err)' : 'var(--bg-surface)'} 2px 4px)`
                                : undefined,
                            boxShadow: proj ? undefined : `inset 0 0 0 1px transparent`,
                          }}
                        />
                      </button>
                    )
                  })}
                </div>

                <span className="hidden text-right text-[12px] tabular-nums xl:block" style={{ color: 'var(--text-muted)' }}>
                  {relativeTime(skill.updated_at, t, locale)}
                </span>
              </div>
            )
          })}
        </div>
      )}
    </section>
  )
}

function PipelineStage({
  value,
  label,
  tone,
  hint,
  onClick,
}: {
  value: number
  label: string
  hint?: string
  tone?: 'warn' | 'error' | 'ok'
  onClick?: () => void
}) {
  const color =
    tone === 'warn'
      ? 'var(--status-warn)'
      : tone === 'error'
        ? 'var(--status-err)'
        : tone === 'ok'
          ? 'var(--status-ok)'
          : 'var(--text-primary)'
  const content = (
    <>
      <span className="tabular-nums text-[17px] leading-none font-semibold" style={{ color }}>
        {value}
      </span>
      <span className="truncate text-[12px]" style={{ color: 'var(--text-secondary)' }}>
        {label}
      </span>
    </>
  )
  const cls = 'flex min-w-0 flex-1 items-center gap-2.5 px-4 py-2.5 text-left'
  return onClick ? (
    <button type="button" onClick={onClick} title={hint} className={`${cls} transition-colors duration-150 hover:bg-[var(--bg-hover)]`}>
      {content}
    </button>
  ) : (
    <div className={cls} title={hint}>{content}</div>
  )
}

function PipelineArrow() {
  return (
    <span className="flex items-center" aria-hidden="true" style={{ color: 'var(--border-strong)' }}>
      <ChevronRight className="h-4 w-4" />
    </span>
  )
}
