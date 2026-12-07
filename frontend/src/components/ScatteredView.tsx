import { AlertTriangle, CheckCircle2, FolderGit2, FolderInput, RefreshCw } from 'lucide-react'
import type { DiscoveredSkill, ScanResult } from '@/lib/types'

interface ScatteredViewProps {
  scan: ScanResult
  busy: boolean
  onRescan: () => void
  onAdopt: (skill: DiscoveredSkill, allowRename?: boolean) => void
  onTrack: (skill: DiscoveredSkill, allowRename?: boolean) => void
  onAdoptAll: () => void
}

export function ScatteredView({
  scan,
  busy,
  onRescan,
  onAdopt,
  onTrack,
  onAdoptAll,
}: ScatteredViewProps) {
  const adoptableCount = scan.unmanaged.filter((u) => !u.is_link && !u.has_conflict).length

  return (
    <main
      className="flex h-full min-w-0 flex-1 flex-col overflow-hidden"
      style={{ backgroundColor: 'var(--bg-surface)' }}
    >
      <header
        className="wails-drag flex shrink-0 items-center justify-between gap-4 border-b px-6 pt-4 pb-3.5"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <div>
          <h1
            className="text-[18px] font-semibold tracking-[-0.02em]"
            style={{ color: 'var(--text-primary)' }}
          >
            Scattered skills
          </h1>
          <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
            Unmanaged skills found in global agent directories and registered workspaces.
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
            <span>Rescan</span>
          </button>
          {adoptableCount > 0 && (
            <button
              type="button"
              disabled={busy}
              onClick={onAdoptAll}
              className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-white transition-colors duration-150 disabled:opacity-50"
              style={{ backgroundColor: 'var(--accent)' }}
            >
              <FolderInput className="h-3.5 w-3.5" />
              <span>Adopt all safe ({adoptableCount})</span>
            </button>
          )}
        </div>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        {scan.unmanaged.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 text-center">
            <CheckCircle2 className="h-7 w-7" style={{ color: 'var(--status-ok)' }} />
            <p className="mt-3 text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
              All discovered skills are managed
            </p>
            <p className="mt-1 max-w-[42ch] text-[13px]" style={{ color: 'var(--text-muted)' }}>
              Scanned {scan.scanned_roots.length} directory root(s) across global agent folders and
              workspaces.
            </p>
          </div>
        ) : (
          <div className="divide-y border-y" style={{ borderColor: 'var(--border-subtle)' }}>
            {scan.unmanaged.map((skill) => (
              <div
                key={skill.path}
                className="flex flex-col justify-between gap-3 py-3.5 sm:flex-row sm:items-center"
                style={{ borderColor: 'var(--border-subtle)' }}
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className="text-[14px] font-medium"
                      style={{ color: 'var(--text-primary)' }}
                    >
                      {skill.name}
                    </span>
                    <span className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
                      {skill.scope}
                      {skill.agent_id ? ` / ${skill.agent_id}` : ''}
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
                        <span>Name matches {skill.conflict_with_skill}</span>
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
                        Existing symlink
                      </span>
                    )}
                  </div>
                  {skill.description && (
                    <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
                      {skill.description}
                    </p>
                  )}
                  <div
                    className="font-mono-code mt-1 truncate text-[13px]"
                    style={{ color: 'var(--text-muted)' }}
                    title={skill.path}
                  >
                    {skill.path}
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-2">
                  {!skill.is_link && (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => onAdopt(skill, skill.has_conflict)}
                      title="Move into canonical store and leave a safe link so the agent keeps working"
                      className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-white transition-colors duration-150 disabled:opacity-50"
                      style={{ backgroundColor: 'var(--accent)' }}
                    >
                      <FolderInput className="h-3.5 w-3.5" />
                      <span>{skill.has_conflict ? 'Adopt as copy ID' : 'Adopt'}</span>
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => onTrack(skill, skill.has_conflict)}
                    title="Keep physical files in place (ideal for Git-tracked workspace skills)"
                    className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
                    style={{
                      backgroundColor: 'var(--bg-subtle)',
                      borderColor: 'var(--border-strong)',
                      color: 'var(--text-primary)',
                    }}
                  >
                    <FolderGit2 className="h-3.5 w-3.5" />
                    <span>Track in place</span>
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </main>
  )
}
