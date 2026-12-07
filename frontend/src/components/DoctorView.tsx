import { AlertCircle, AlertTriangle, CheckCircle2, Info, RefreshCw, Wrench } from 'lucide-react'
import type { DoctorIssue, DoctorReport } from '@/lib/types'

interface DoctorViewProps {
  report: DoctorReport
  busy: boolean
  onRecheck: () => void
  onFixAll: () => void
  onFixOne: (issueId: string) => void
}

export function DoctorView({ report, busy, onRecheck, onFixAll, onFixOne }: DoctorViewProps) {
  const fixableCount = report.issues.filter((i) => i.auto_fixable && !i.fixed).length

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
            Doctor
          </h1>
          <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
            Audits broken links, copy drift, name collisions, and SKILL.md frontmatter without
            touching unmanaged directories.
          </p>
        </div>

        <div className="wails-nodrag flex items-center gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={onRecheck}
            className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
            style={{
              backgroundColor: 'var(--bg-subtle)',
              borderColor: 'var(--border-strong)',
              color: 'var(--text-primary)',
            }}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? 'animate-spin' : ''}`} />
            <span>Re-run check</span>
          </button>
          {fixableCount > 0 && (
            <button
              type="button"
              disabled={busy}
              onClick={onFixAll}
              className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-white transition-colors duration-150 disabled:opacity-50"
              style={{ backgroundColor: 'var(--accent)' }}
            >
              <Wrench className="h-3.5 w-3.5" />
              <span>Auto-fix safe ({fixableCount})</span>
            </button>
          )}
        </div>
      </header>

      {/* Summary bar */}
      <div
        className="flex shrink-0 flex-wrap items-center gap-6 border-b px-6 py-2.5 text-[13px]"
        style={{ backgroundColor: 'var(--bg-canvas)', borderColor: 'var(--border-subtle)' }}
      >
        <span className="tabular-nums" style={{ color: 'var(--text-secondary)' }}>
          Managed skills: <strong style={{ color: 'var(--text-primary)' }}>{report.skill_count}</strong>
        </span>
        <span className="tabular-nums" style={{ color: 'var(--status-err)' }}>
          Errors: <strong>{report.error_count}</strong>
        </span>
        <span className="tabular-nums" style={{ color: 'var(--status-warn)' }}>
          Warnings: <strong>{report.warning_count}</strong>
        </span>
        <span className="tabular-nums" style={{ color: 'var(--text-muted)' }}>
          Info: <strong>{report.info_count}</strong>
        </span>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        {report.issues.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 text-center">
            <CheckCircle2 className="h-7 w-7" style={{ color: 'var(--status-ok)' }} />
            <p className="mt-3 text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
              Everything is healthy
            </p>
            <p className="mt-1 max-w-[40ch] text-[13px]" style={{ color: 'var(--text-muted)' }}>
              All {report.skill_count} managed skill(s), projections, and SKILL.md files passed
              verification.
            </p>
          </div>
        ) : (
          <div className="divide-y border-y" style={{ borderColor: 'var(--border-subtle)' }}>
            {report.issues.map((issue) => (
              <IssueRow key={issue.id} issue={issue} busy={busy} onFix={() => onFixOne(issue.id)} />
            ))}
          </div>
        )}
      </div>
    </main>
  )
}

function IssueRow({
  issue,
  busy,
  onFix,
}: {
  issue: DoctorIssue
  busy: boolean
  onFix: () => void
}) {
  const icon = issue.fixed ? (
    <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" style={{ color: 'var(--status-ok)' }} />
  ) : issue.severity === 'error' ? (
    <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" style={{ color: 'var(--status-err)' }} />
  ) : issue.severity === 'warning' ? (
    <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" style={{ color: 'var(--status-warn)' }} />
  ) : (
    <Info className="mt-0.5 h-4 w-4 shrink-0" style={{ color: 'var(--text-muted)' }} />
  )

  return (
    <div
      className="flex flex-col justify-between gap-3 py-3.5 sm:flex-row sm:items-start"
      style={{ borderColor: 'var(--border-subtle)' }}
    >
      <div className="flex min-w-0 flex-1 items-start gap-2.5">
        {icon}
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[14px] font-medium" style={{ color: 'var(--text-primary)' }}>
              {issue.message}
            </span>
            <span
              className="font-mono-code rounded px-1.5 py-0.5 text-[13px]"
              style={{ backgroundColor: 'var(--bg-subtle)', color: 'var(--text-secondary)' }}
            >
              {issue.kind}
            </span>
          </div>
          {issue.target_path && (
            <div
              className="font-mono-code mt-1 truncate text-[13px]"
              style={{ color: 'var(--text-muted)' }}
              title={issue.target_path}
            >
              {issue.target_path}
            </div>
          )}
          {issue.remediation && !issue.fixed && (
            <p className="mt-1 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
              {issue.remediation}
            </p>
          )}
          {issue.fix_error && (
            <p className="mt-1 text-[13px]" style={{ color: 'var(--status-err)' }}>
              Repair failed: {issue.fix_error}
            </p>
          )}
        </div>
      </div>

      <div className="flex shrink-0 items-center">
        {issue.fixed ? (
          <span
            className="rounded px-2 py-1 text-[13px] font-medium"
            style={{ backgroundColor: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
          >
            Repaired
          </span>
        ) : issue.auto_fixable ? (
          <button
            type="button"
            disabled={busy}
            onClick={onFix}
            className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
            style={{
              backgroundColor: 'var(--bg-subtle)',
              borderColor: 'var(--border-strong)',
              color: 'var(--text-primary)',
            }}
          >
            <Wrench className="h-3.5 w-3.5" />
            <span>Fix</span>
          </button>
        ) : (
          <span className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
            Manual review
          </span>
        )}
      </div>
    </div>
  )
}
