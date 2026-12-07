import {
  Activity,
  FolderKanban,
  Layers,
  Plus,
  Radar,
  Search,
  Settings,
  Terminal,
} from 'lucide-react'
import type { AgentView, NavSection, WorkspaceView } from '@/lib/types'

interface LeftRailProps {
  section: NavSection
  onSelect: (next: NavSection) => void
  totalSkills: number
  agents: AgentView[]
  workspaces: WorkspaceView[]
  scatteredCount: number
  doctorIssueCount: number
  doctorErrorCount: number
  onOpenCommandPalette: () => void
  onOpenInstall: () => void
  onOpenScaffold: () => void
  isMacDesktop: boolean
}

export function LeftRail({
  section,
  onSelect,
  totalSkills,
  agents,
  workspaces,
  scatteredCount,
  doctorIssueCount,
  doctorErrorCount,
  onOpenCommandPalette,
  onOpenInstall,
  onOpenScaffold,
  isMacDesktop,
}: LeftRailProps) {
  const isSelected = (candidate: NavSection): boolean => {
    if (candidate.kind !== section.kind) return false
    if (candidate.kind === 'agent' && section.kind === 'agent') {
      return candidate.agentId === section.agentId
    }
    if (candidate.kind === 'workspaces' && section.kind === 'workspaces') {
      return candidate.workspacePath === section.workspacePath
    }
    return true
  }

  return (
    <aside
      className="flex h-full w-[232px] shrink-0 flex-col border-r"
      style={{ backgroundColor: 'var(--bg-canvas)', borderColor: 'var(--border-subtle)' }}
    >
      {/* Top titlebar / brand header */}
      <div
        className={`wails-drag flex items-center justify-between px-3.5 ${
          isMacDesktop ? 'pt-9 pb-2.5' : 'pt-3.5 pb-2.5'
        }`}
      >
        <div className="flex items-center gap-2">
          <div
            className="flex h-6 w-6 items-center justify-center rounded-md font-semibold text-[13px]"
            style={{ backgroundColor: 'var(--accent)', color: '#ffffff' }}
            aria-hidden="true"
          >
            S
          </div>
          <span
            className="text-[15px] font-semibold tracking-[-0.02em]"
            style={{ color: 'var(--text-primary)' }}
          >
            SkillX
          </span>
        </div>

        <div className="wails-nodrag flex items-center gap-1">
          <button
            type="button"
            onClick={onOpenInstall}
            title="Install skill (Cmd/Ctrl+I)"
            className="flex h-7 w-7 items-center justify-center rounded-md border transition-colors duration-150 hover:opacity-90"
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderColor: 'var(--border-subtle)',
              color: 'var(--text-primary)',
            }}
          >
            <Plus className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {/* Quick Command Palette Trigger */}
      <div className="px-3 pb-2.5">
        <button
          type="button"
          onClick={onOpenCommandPalette}
          className="flex w-full items-center justify-between rounded-md border px-2.5 py-1.5 text-[13px] transition-colors duration-150"
          style={{
            backgroundColor: 'var(--bg-surface)',
            borderColor: 'var(--border-subtle)',
            color: 'var(--text-muted)',
          }}
        >
          <span className="flex items-center gap-2">
            <Search className="h-3.5 w-3.5" />
            <span>Quick jump</span>
          </span>
          <kbd
            className="font-mono-code rounded border px-1.5 py-0.5 text-[13px] leading-none"
            style={{
              backgroundColor: 'var(--bg-subtle)',
              borderColor: 'var(--border-subtle)',
              color: 'var(--text-secondary)',
            }}
          >
            ⌘K
          </kbd>
        </button>
      </div>

      {/* Scrollable navigation list */}
      <nav className="flex-1 overflow-y-auto px-2 pb-3" aria-label="Primary navigation">
        <div className="space-y-0.5">
          <RailItem
            active={isSelected({ kind: 'all' })}
            icon={<Layers className="h-4 w-4" />}
            label="All skills"
            count={totalSkills}
            onClick={() => onSelect({ kind: 'all' })}
          />
          <RailItem
            active={isSelected({ kind: 'scattered' })}
            icon={<Radar className="h-4 w-4" />}
            label="Scattered"
            count={scatteredCount}
            badgeTone={scatteredCount > 0 ? 'warn' : undefined}
            onClick={() => onSelect({ kind: 'scattered' })}
          />
          <RailItem
            active={isSelected({ kind: 'doctor' })}
            icon={<Activity className="h-4 w-4" />}
            label="Doctor"
            count={doctorIssueCount}
            badgeTone={
              doctorErrorCount > 0 ? 'error' : doctorIssueCount > 0 ? 'warn' : undefined
            }
            onClick={() => onSelect({ kind: 'doctor' })}
          />
        </div>

        {/* Detected Agents */}
        <div className="mt-5">
          <div
            className="px-2.5 pb-1.5 text-[13px] font-medium"
            style={{ color: 'var(--text-muted)' }}
          >
            Agents
          </div>
          <div className="space-y-0.5">
            {agents.map((agent) => (
              <RailItem
                key={agent.id}
                active={isSelected({ kind: 'agent', agentId: agent.id })}
                icon={
                  <span className="relative flex h-4 w-4 items-center justify-center">
                    <Terminal className="h-3.5 w-3.5" />
                    {agent.installed && (
                      <span
                        className="absolute -right-0.5 -bottom-0.5 h-1.5 w-1.5 rounded-full"
                        style={{ backgroundColor: 'var(--status-ok)' }}
                        title="Detected on this machine"
                      />
                    )}
                  </span>
                }
                label={agent.display_name}
                count={agent.active_skill_count}
                dim={!agent.installed && agent.active_skill_count === 0}
                onClick={() => onSelect({ kind: 'agent', agentId: agent.id })}
              />
            ))}
          </div>
        </div>

        {/* Workspaces */}
        <div className="mt-5">
          <div className="flex items-center justify-between px-2.5 pb-1.5">
            <span className="text-[13px] font-medium" style={{ color: 'var(--text-muted)' }}>
              Workspaces
            </span>
            <button
              type="button"
              onClick={() => onSelect({ kind: 'workspaces' })}
              className="rounded px-1 text-[13px] transition-colors duration-150 hover:underline"
              style={{ color: 'var(--text-muted)' }}
            >
              Manage
            </button>
          </div>
          <div className="space-y-0.5">
            {workspaces.length === 0 ? (
              <button
                type="button"
                onClick={() => onSelect({ kind: 'workspaces' })}
                className="flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-[13px] transition-colors duration-150"
                style={{ color: 'var(--text-muted)' }}
              >
                <FolderKanban className="h-3.5 w-3.5 shrink-0" />
                <span className="truncate">Add workspace</span>
              </button>
            ) : (
              workspaces.map((ws) => (
                <RailItem
                  key={ws.path}
                  active={isSelected({ kind: 'workspaces', workspacePath: ws.path })}
                  icon={<FolderKanban className="h-3.5 w-3.5" />}
                  label={ws.name}
                  count={ws.active_skill_count}
                  onClick={() => onSelect({ kind: 'workspaces', workspacePath: ws.path })}
                />
              ))
            )}
          </div>
        </div>
      </nav>

      {/* Bottom footer actions */}
      <div
        className="flex items-center justify-between border-t px-2.5 py-2"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <button
          type="button"
          onClick={() => onSelect({ kind: 'settings' })}
          className="flex items-center gap-2 rounded-md px-2 py-1.5 text-[13px] font-medium transition-colors duration-150"
          style={{
            backgroundColor: isSelected({ kind: 'settings' }) ? 'var(--bg-selected)' : 'transparent',
            color: isSelected({ kind: 'settings' }) ? 'var(--accent)' : 'var(--text-secondary)',
          }}
        >
          <Settings className="h-4 w-4" />
          <span>Settings</span>
        </button>
        <button
          type="button"
          onClick={onOpenScaffold}
          className="rounded-md px-2 py-1.5 text-[13px] font-medium transition-colors duration-150 hover:opacity-85"
          style={{ color: 'var(--accent)' }}
        >
          New skill
        </button>
      </div>
    </aside>
  )
}

interface RailItemProps {
  active: boolean
  icon: React.ReactNode
  label: string
  count?: number
  badgeTone?: 'warn' | 'error'
  dim?: boolean
  onClick: () => void
}

function RailItem({ active, icon, label, count, badgeTone, dim, onClick }: RailItemProps) {
  const badgeStyle =
    badgeTone === 'error'
      ? { backgroundColor: 'var(--status-err-bg)', color: 'var(--status-err)' }
      : badgeTone === 'warn'
        ? { backgroundColor: 'var(--status-warn-bg)', color: 'var(--status-warn)' }
        : { color: active ? 'var(--accent)' : 'var(--text-muted)' }

  return (
    <button
      type="button"
      onClick={onClick}
      className="flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-1.5 text-left text-[13px] transition-colors duration-150"
      style={{
        backgroundColor: active ? 'var(--bg-selected)' : 'transparent',
        color: active
          ? 'var(--accent)'
          : dim
            ? 'var(--text-muted)'
            : 'var(--text-primary)',
        fontWeight: active ? 500 : 400,
      }}
    >
      <span className="flex min-w-0 items-center gap-2">
        <span
          className="shrink-0"
          style={{ color: active ? 'var(--accent)' : 'var(--text-muted)' }}
        >
          {icon}
        </span>
        <span className="truncate">{label}</span>
      </span>
      {typeof count === 'number' && (count > 0 || badgeTone) && (
        <span
          className={`tabular-nums shrink-0 text-[13px] font-medium ${
            badgeTone ? 'rounded px-1.5 py-0.5 leading-none' : ''
          }`}
          style={badgeStyle}
        >
          {count}
        </span>
      )}
    </button>
  )
}
