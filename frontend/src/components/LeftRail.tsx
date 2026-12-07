import {
  Activity,
  FolderKanban,
  Layers,
  Plus,
  Radar,
  Search,
  Settings,
} from 'lucide-react'
import { LogoMark } from '@/components/Logo'
import { AgentMark } from '@/lib/agents'
import { useT } from '@/lib/i18n'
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
  /** Latest release version when an update is available. */
  updateAvailable?: string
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
  updateAvailable,
  isMacDesktop,
}: LeftRailProps) {
  const { t } = useT()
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
      className="flex h-full w-[236px] shrink-0 flex-col border-r"
      style={{ backgroundColor: 'var(--bg-sidebar)', borderColor: 'var(--border-subtle)' }}
    >
      {/* macOS: the inset traffic lights own the top 52px; keep it clear and draggable. */}
      {isMacDesktop && <div className="wails-drag h-[52px] shrink-0" aria-hidden="true" />}

      <div
        className={`wails-drag flex items-center justify-between px-3.5 pb-3 ${
          isMacDesktop ? 'pt-0' : 'pt-4'
        }`}
      >
        <div className="flex items-center gap-2">
          <LogoMark size={22} />
          <span
            className="text-[15px] font-semibold tracking-[-0.01em]"
            style={{ color: 'var(--text-primary)' }}
          >
            SkillDeck
          </span>
        </div>

        <div className="wails-nodrag flex items-center gap-1">
          <button
            type="button"
            onClick={onOpenInstall}
            title={t('rail.installTitle')}
            aria-label={t('rail.installAria')}
            className="flex h-7 w-7 items-center justify-center rounded-md transition-colors duration-150 hover:bg-[var(--bg-hover)]"
            style={{ color: 'var(--text-secondary)' }}
          >
            <Plus className="h-4 w-4" />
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
            <span>{t('rail.quickJump')}</span>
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
      <nav className="flex-1 overflow-y-auto px-2 pb-3" aria-label={t('rail.nav')}>
        <div className="space-y-0.5">
          <RailItem
            active={isSelected({ kind: 'all' })}
            icon={<Layers className="h-4 w-4" />}
            label={t('rail.allSkills')}
            count={totalSkills}
            onClick={() => onSelect({ kind: 'all' })}
          />
          <RailItem
            active={isSelected({ kind: 'scattered' })}
            icon={<Radar className="h-4 w-4" />}
            label={t('rail.scattered')}
            count={scatteredCount}
            badgeTone={scatteredCount > 0 ? 'warn' : undefined}
            onClick={() => onSelect({ kind: 'scattered' })}
          />
          <RailItem
            active={isSelected({ kind: 'doctor' })}
            icon={<Activity className="h-4 w-4" />}
            label={t('rail.doctor')}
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
            className="px-2.5 pb-1 text-[11px] font-semibold"
            style={{ color: 'var(--text-muted)' }}
          >
            {t('rail.agents')}
          </div>
          <div className="space-y-0.5">
            {agents.map((agent) => (
              <RailItem
                key={agent.id}
                active={isSelected({ kind: 'agent', agentId: agent.id })}
                icon={<AgentMark id={agent.id} displayName={agent.display_name} size={20} />}
                hint={agent.installed ? undefined : t('rail.notDetected')}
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
            <span className="text-[11px] font-semibold" style={{ color: 'var(--text-muted)' }}>
              {t('rail.workspaces')}
            </span>
            <button
              type="button"
              onClick={() => onSelect({ kind: 'workspaces' })}
              className="rounded px-1 text-[11px] font-medium transition-colors duration-150 hover:underline"
              style={{ color: 'var(--text-muted)' }}
            >
              {t('rail.manage')}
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
                <span className="truncate">{t('rail.addWorkspace')}</span>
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
          <span>{t('rail.settings')}</span>
          {updateAvailable && (
            <span
              className="rounded px-1.5 py-px text-[11px] font-semibold text-[var(--on-accent)]"
              style={{ backgroundColor: 'var(--accent)' }}
              title={t('rail.updateAvailable', { version: updateAvailable })}
            >
              {t('rail.update')}
            </span>
          )}
        </button>
        <button
          type="button"
          onClick={onOpenScaffold}
          className="rounded-md px-2 py-1.5 text-[13px] font-medium transition-colors duration-150 hover:opacity-85"
          style={{ color: 'var(--accent)' }}
        >
          {t('rail.newSkill')}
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
  hint?: string
  onClick: () => void
}

function RailItem({ active, icon, label, count, badgeTone, dim, hint, onClick }: RailItemProps) {
  const countColor = active
    ? 'var(--on-accent)'
    : badgeTone === 'error'
      ? 'var(--status-err)'
      : badgeTone === 'warn'
        ? 'var(--status-warn)'
        : 'var(--text-muted)'

  return (
    <button
      type="button"
      onClick={onClick}
      title={hint}
      aria-current={active ? 'page' : undefined}
      className={`flex h-8 w-full items-center justify-between gap-2 rounded-md px-2 text-left text-[13px] transition-colors duration-150 ${
        active ? '' : 'hover:bg-[var(--bg-hover)]'
      }`}
      style={{
        backgroundColor: active ? 'var(--accent)' : 'transparent',
        color: active ? 'var(--on-accent)' : dim ? 'var(--text-muted)' : 'var(--text-primary)',
        fontWeight: active ? 500 : 400,
      }}
    >
      <span className="flex min-w-0 items-center gap-2">
        <span
          className="flex w-5 shrink-0 justify-center"
          style={{ color: active ? 'var(--on-accent)' : 'var(--text-muted)', opacity: dim ? 0.6 : 1 }}
        >
          {icon}
        </span>
        <span className="truncate">{label}</span>
      </span>
      {typeof count === 'number' && (count > 0 || badgeTone) && (
        <span
          className="tabular-nums shrink-0 text-[12px] font-medium"
          style={{ color: countColor }}
        >
          {count}
        </span>
      )}
    </button>
  )
}
