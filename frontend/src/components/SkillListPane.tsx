import { useRef, useEffect } from 'react'
import {
  AlertTriangle,
  FolderGit2,
  FolderInput,
  GitBranch,
  Plus,
  Search,
  Sparkles,
  X,
} from 'lucide-react'
import type { AgentView, SkillView, SourceType } from '@/lib/types'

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
}

const SHORT_AGENT_LABEL: Record<string, string> = {
  'claude-code': 'Claude',
  cursor: 'Cursor',
  codex: 'Codex',
  'gemini-cli': 'Gemini',
  opencode: 'OpenCode',
  copilot: 'Copilot',
}

function shortAgentLabel(agent: AgentView): string {
  return SHORT_AGENT_LABEL[agent.id] ?? agent.display_name.slice(0, 10)
}

function SourceIcon({ type }: { type: SourceType }) {
  const props = { className: 'h-3.5 w-3.5 shrink-0', style: { color: 'var(--text-muted)' } }
  switch (type) {
    case 'git':
      return <GitBranch {...props} aria-label="Git source" />
    case 'local-adopted':
      return <FolderInput {...props} aria-label="Adopted into store" />
    case 'local-tracked':
      return <FolderGit2 {...props} aria-label="Tracked in place" />
    case 'scaffolded':
      return <Sparkles {...props} aria-label="Scaffolded locally" />
  }
}

const SOURCE_FILTERS: Array<{ value: SourceType | 'all'; label: string }> = [
  { value: 'all', label: 'All' },
  { value: 'git', label: 'Git' },
  { value: 'local-adopted', label: 'Adopted' },
  { value: 'local-tracked', label: 'Tracked' },
  { value: 'scaffolded', label: 'Created' },
]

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
}: SkillListPaneProps) {
  const listRef = useRef<HTMLDivElement>(null)

  // Keep selected row visible during keyboard j/k navigation.
  useEffect(() => {
    if (!selectedSkillId || !listRef.current) return
    const activeEl = listRef.current.querySelector<HTMLElement>(
      `[data-skill-id="${CSS.escape(selectedSkillId)}"]`,
    )
    activeEl?.scrollIntoView({ block: 'nearest' })
  }, [selectedSkillId])

  // Prioritize installed agents (or first 6) for compact inline activation pills.
  const pillAgents = agents.slice(0, 6)

  return (
    <section
      className="flex h-full w-[360px] shrink-0 flex-col border-r"
      style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
      aria-label="Skills list"
    >
      {/* Header + instant search */}
      <div
        className="wails-drag shrink-0 border-b px-3.5 pt-3.5 pb-2.5"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <div className="mb-2.5 flex items-center justify-between gap-2">
          <h1
            className="truncate text-[16px] font-semibold tracking-[-0.02em]"
            style={{ color: 'var(--text-primary)' }}
          >
            {title}
          </h1>
          <span
            className="tabular-nums text-[13px] font-medium"
            style={{ color: 'var(--text-muted)' }}
          >
            {skills.length}
          </span>
        </div>

        <div className="wails-nodrag relative">
          <Search
            className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2"
            style={{ color: 'var(--text-muted)' }}
          />
          <input
            ref={searchInputRef}
            type="text"
            value={searchQuery}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder="Filter skills (/)"
            className="w-full rounded-md border py-1.5 pr-7 pl-8 text-[13px] transition-colors duration-150 focus:outline-none"
            style={{
              backgroundColor: 'var(--bg-subtle)',
              borderColor: 'var(--border-subtle)',
              color: 'var(--text-primary)',
            }}
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => onSearchChange('')}
              aria-label="Clear filter"
              className="absolute top-1/2 right-2 -translate-y-1/2 rounded p-0.5 transition-colors duration-150"
              style={{ color: 'var(--text-muted)' }}
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>

        {/* Connected segmented source filter */}
        <div
          className="wails-nodrag mt-2 inline-flex w-full rounded-md border p-0.5"
          style={{
            backgroundColor: 'var(--bg-subtle)',
            borderColor: 'var(--border-subtle)',
          }}
          role="tablist"
          aria-label="Filter by source"
        >
          {SOURCE_FILTERS.map((item) => {
            const active = sourceFilter === item.value
            return (
              <button
                key={item.value}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => onSourceFilterChange(item.value)}
                className="flex-1 rounded-[4px] py-1 text-[13px] font-medium transition-colors duration-150"
                style={{
                  backgroundColor: active ? 'var(--bg-surface)' : 'transparent',
                  color: active ? 'var(--text-primary)' : 'var(--text-muted)',
                  boxShadow: active ? '0 1px 2px rgba(0,0,0,0.06)' : 'none',
                }}
              >
                {item.label}
              </button>
            )
          })}
        </div>
      </div>

      {/* High-density rows */}
      <div ref={listRef} className="flex-1 overflow-y-auto divide-y" style={{ borderColor: 'var(--border-subtle)' }}>
        {skills.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center px-6 text-center">
            <p className="text-[14px] font-medium" style={{ color: 'var(--text-primary)' }}>
              {searchQuery ? 'No matching skills' : 'No skills in this view'}
            </p>
            <p className="mt-1 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {searchQuery
                ? 'Try another keyword or clear the source filter.'
                : 'Paste a GitHub URL, drop a folder onto the window, or scaffold a new skill.'}
            </p>
            {!searchQuery && (
              <div className="mt-4 flex items-center gap-2">
                <button
                  type="button"
                  onClick={onOpenInstall}
                  className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-white transition-colors duration-150"
                  style={{ backgroundColor: 'var(--accent)' }}
                >
                  <Plus className="h-3.5 w-3.5" />
                  <span>Install skill</span>
                </button>
                <button
                  type="button"
                  onClick={onOpenScaffold}
                  className="rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150"
                  style={{
                    borderColor: 'var(--border-strong)',
                    color: 'var(--text-primary)',
                  }}
                >
                  Create new
                </button>
              </div>
            )}
          </div>
        ) : (
          skills.map((skill) => {
            const selected = skill.id === selectedSkillId
            const activeAgentMap = new Map(
              skill.projections
                .filter((p) => p.target_type === 'agent')
                .map((p) => [p.target_id, p]),
            )

            return (
              <div
                key={skill.id}
                data-skill-id={skill.id}
                role="button"
                tabIndex={0}
                onClick={() => onSelectSkill(skill.id)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault()
                    onSelectSkill(skill.id)
                  }
                }}
                className="cursor-pointer px-3.5 py-2.5 transition-colors duration-150"
                style={{
                  backgroundColor: selected ? 'var(--bg-selected)' : 'transparent',
                  borderColor: 'var(--border-subtle)',
                }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <SourceIcon type={skill.source_type} />
                    <span
                      className="truncate text-[14px] font-medium"
                      style={{ color: 'var(--text-primary)' }}
                    >
                      {skill.name || skill.id}
                    </span>
                  </div>
                  {!skill.healthy && (
                    <span
                      className="shrink-0"
                      title={`${skill.error_count} error(s), ${skill.warning_count} warning(s)`}
                      style={{
                        color:
                          skill.error_count > 0 ? 'var(--status-err)' : 'var(--status-warn)',
                      }}
                    >
                      <AlertTriangle className="h-3.5 w-3.5" />
                    </span>
                  )}
                </div>

                <p
                  className="mt-0.5 line-clamp-1 text-[13px]"
                  style={{ color: 'var(--text-secondary)' }}
                >
                  {skill.description || 'No description provided in SKILL.md'}
                </p>

                {/* Inline clickable Agent Activation Pills */}
                <div className="mt-2 flex flex-wrap items-center gap-1">
                  {pillAgents.map((agent) => {
                    const proj = activeAgentMap.get(agent.id)
                    const active = Boolean(proj)
                    const busy = busyKeys.has(`${skill.id}:${agent.id}`)
                    const unhealthy =
                      proj && proj.status !== 'ok'
                        ? proj.status === 'drift'
                          ? 'warn'
                          : 'error'
                        : null

                    const pillStyle = active
                      ? unhealthy === 'error'
                        ? {
                            backgroundColor: 'var(--status-err-bg)',
                            borderColor: 'var(--status-err)',
                            color: 'var(--status-err)',
                          }
                        : unhealthy === 'warn'
                          ? {
                              backgroundColor: 'var(--status-warn-bg)',
                              borderColor: 'var(--status-warn)',
                              color: 'var(--status-warn)',
                            }
                          : {
                              backgroundColor: 'var(--accent-soft)',
                              borderColor: 'var(--accent-border)',
                              color: 'var(--accent)',
                            }
                      : {
                          backgroundColor: 'transparent',
                          borderColor: 'var(--border-subtle)',
                          color: 'var(--text-muted)',
                        }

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
                          active
                            ? `Disable on ${agent.display_name} (${proj?.mode}, ${proj?.status})`
                            : `Enable on ${agent.display_name}`
                        }
                        className="inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-[13px] leading-tight font-medium transition-colors duration-150 hover:opacity-90 disabled:opacity-50"
                        style={pillStyle}
                      >
                        <span
                          className="h-1.5 w-1.5 rounded-full"
                          style={{
                            backgroundColor: active
                              ? unhealthy === 'error'
                                ? 'var(--status-err)'
                                : unhealthy === 'warn'
                                  ? 'var(--status-warn)'
                                  : 'var(--accent)'
                              : 'var(--border-strong)',
                          }}
                        />
                        <span>{shortAgentLabel(agent)}</span>
                      </button>
                    )
                  })}
                </div>
              </div>
            )
          })
        )}
      </div>
    </section>
  )
}
