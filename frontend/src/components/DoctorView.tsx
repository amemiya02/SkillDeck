import { AlertCircle, AlertTriangle, CheckCircle2, Info, Link2, RefreshCw, Wrench } from 'lucide-react'
import { useT, type TFunction, type TKey } from '@/lib/i18n'
import { baseName, displayPath } from '@/lib/paths'
import type { DoctorIssue, DoctorReport } from '@/lib/types'

/** Localized one-line title and remediation derived from the structured fields. */
function issueText(issue: DoctorIssue, t: TFunction): { title: string; fix: string } {
  let key: string = issue.kind
  if (issue.kind === 'name_collision') {
    key = issue.auto_fixable ? 'name_collision.dup' : issue.skill_id ? 'name_collision.differs' : 'name_collision.multi'
  }
  const vars = { skill: issue.skill_id || baseName(issue.target_path) }
  return { title: t(`doctor.t.${key}` as TKey, vars), fix: t(`doctor.r.${key}` as TKey, vars) }
}

interface DoctorViewProps {
  report: DoctorReport
  busy: boolean
  onRecheck: () => void
  onFixAll: () => void
  onFixOne: (issueId: string) => void
  /** Keep the library version for a differing duplicate copy (the copy is backed up). */
  onMerge: (path: string, force: boolean) => void
}

export function DoctorView({ report, busy, onRecheck, onFixAll, onFixOne, onMerge }: DoctorViewProps) {
  const { t } = useT()
  const fixableCount = report.issues.filter((i) => i.auto_fixable && !i.fixed).length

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
            {t('doctor.title')}
          </h1>
          <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
            {t('doctor.subtitle')}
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
            <span>{t('doctor.recheck')}</span>
          </button>
          {fixableCount > 0 && (
            <button
              type="button"
              disabled={busy}
              onClick={onFixAll}
              className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-[var(--on-accent)] transition-colors duration-150 disabled:opacity-50"
              style={{ backgroundColor: 'var(--accent)' }}
            >
              <Wrench className="h-3.5 w-3.5" />
              <span>{t('doctor.fixAll', { count: fixableCount })}</span>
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
          {t('doctor.managed')} <strong style={{ color: 'var(--text-primary)' }}>{report.skill_count}</strong>
        </span>
        <span className="tabular-nums" style={{ color: 'var(--status-err)' }}>
          {t('doctor.errors')} <strong>{report.error_count}</strong>
        </span>
        <span className="tabular-nums" style={{ color: 'var(--status-warn)' }}>
          {t('doctor.warnings')} <strong>{report.warning_count}</strong>
        </span>
        <span className="tabular-nums" style={{ color: 'var(--text-muted)' }}>
          {t('doctor.info')} <strong>{report.info_count}</strong>
        </span>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        {report.issues.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 text-center">
            <CheckCircle2 className="h-7 w-7" style={{ color: 'var(--status-ok)' }} />
            <p className="mt-3 text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
              {t('doctor.healthy')}
            </p>
            <p className="mt-1 max-w-[40ch] text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('doctor.healthyHint', { count: report.skill_count })}
            </p>
          </div>
        ) : (
          <div className="divide-y border-y" style={{ borderColor: 'var(--border-subtle)' }}>
            {report.issues.map((issue) => (
              <IssueRow key={issue.id} issue={issue} busy={busy} onFix={() => onFixOne(issue.id)}  onMerge={() => issue.target_path && onMerge(issue.target_path, true)} />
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
  onMerge,
}: {
  issue: DoctorIssue
  busy: boolean
  onFix: () => void
  onMerge: () => void
}) {
  const { t } = useT()
  const text = issueText(issue, t)
  // The backend message only adds information for frontmatter findings (the parser's own words).
  const detail =
    issue.kind === 'invalid_frontmatter' ? issue.message.replace(/^skill "[^"]*" frontmatter:\s*/, '') : ''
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
              {text.title}
            </span>
            <span
              className="font-mono-code rounded px-1.5 py-0.5 text-[13px]"
              style={{ backgroundColor: 'var(--bg-subtle)', color: 'var(--text-secondary)' }}
            >
              {issue.kind}
            </span>
          </div>
          {detail && (
            <p className="mt-1 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
              {detail}
            </p>
          )}
          {issue.target_path && (
            <div
              className="font-mono-code mt-1 truncate text-[13px]"
              style={{ color: 'var(--text-muted)' }}
              title={issue.target_path}
            >
              {displayPath(issue.target_path)}
            </div>
          )}
          {issue.remediation && !issue.fixed && (
            <p className="mt-1 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
              {text.fix}
            </p>
          )}
          {issue.fix_error && (
            <p className="mt-1 text-[13px]" style={{ color: 'var(--status-err)' }}>
              {t('doctor.repairFailed', { error: issue.fix_error })}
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
            {t('doctor.repaired')}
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
            <span>{t('doctor.fix')}</span>
          </button>
        ) : issue.kind === 'name_collision' && issue.target_path ? (
          <button
            type="button"
            disabled={busy}
            onClick={onMerge}
            title={t('doctor.mergeHint')}
            className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
            style={{
              backgroundColor: 'var(--bg-subtle)',
              borderColor: 'var(--border-strong)',
              color: 'var(--text-primary)',
            }}
          >
            <Link2 className="h-3.5 w-3.5" />
            <span>{t('doctor.useLibrary')}</span>
          </button>
        ) : (
          <span className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
            {t('doctor.manual')}
          </span>
        )}
      </div>
    </div>
  )
}
