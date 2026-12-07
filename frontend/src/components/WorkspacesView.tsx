import { useState } from 'react'
import { FolderKanban, FolderOpen, FolderPlus, Trash2 } from 'lucide-react'
import { api, isWailsDesktop } from '@/lib/api'
import { useT } from '@/lib/i18n'
import type { WorkspaceView } from '@/lib/types'

interface WorkspacesViewProps {
  workspaces: WorkspaceView[]
  onAddWorkspace: (path: string, name?: string) => Promise<void>
  onRemoveWorkspace: (path: string) => Promise<void>
  onInspectWorkspace: (path: string) => void
  onReveal: (path: string) => void
}

export function WorkspacesView({
  workspaces,
  onAddWorkspace,
  onRemoveWorkspace,
  onInspectWorkspace,
  onReveal,
}: WorkspacesViewProps) {
  const { t } = useT()
  const [pathInput, setPathInput] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const handleAdd = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!pathInput.trim()) return
    setSubmitting(true)
    try {
      await onAddWorkspace(pathInput.trim())
      setPathInput('')
    } finally {
      setSubmitting(false)
    }
  }

  const handleBrowse = async () => {
    const picked = await api.pickDirectory(t('ws.pick'))
    if (picked) {
      setSubmitting(true)
      try {
        await onAddWorkspace(picked)
      } finally {
        setSubmitting(false)
      }
    }
  }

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
            {t('rail.workspaces')}
          </h1>
          <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
            {t('ws.subtitle')}
          </p>
        </div>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
        <form onSubmit={handleAdd} className="mb-6 flex max-w-[680px] items-center gap-2">
          <input
            type="text"
            value={pathInput}
            onChange={(e) => setPathInput(e.target.value)}
            placeholder={t('ws.placeholder')}
            className="font-mono-code flex-1 rounded-md border px-3 py-1.5 text-[13px]"
            style={{
              backgroundColor: 'var(--bg-subtle)',
              borderColor: 'var(--border-subtle)',
              color: 'var(--text-primary)',
            }}
          />
          {isWailsDesktop() && (
            <button
              type="button"
              onClick={handleBrowse}
              className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150"
              style={{
                backgroundColor: 'var(--bg-subtle)',
                borderColor: 'var(--border-strong)',
                color: 'var(--text-primary)',
              }}
            >
              <FolderOpen className="h-3.5 w-3.5" />
              <span>{t('ws.browse')}</span>
            </button>
          )}
          <button
            type="submit"
            disabled={submitting || !pathInput.trim()}
            className="inline-flex items-center gap-1.5 rounded-md px-3.5 py-1.5 text-[13px] font-medium text-[var(--on-accent)] transition-colors duration-150 disabled:opacity-50"
            style={{ backgroundColor: 'var(--accent)' }}
          >
            <FolderPlus className="h-3.5 w-3.5" />
            <span>{t('ws.register')}</span>
          </button>
        </form>

        {workspaces.length === 0 ? (
          <div className="py-12 text-center">
            <FolderKanban className="mx-auto h-7 w-7" style={{ color: 'var(--text-muted)' }} />
            <p className="mt-3 text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
              {t('ws.emptyTitle')}
            </p>
            <p className="mt-1 text-[13px]" style={{ color: 'var(--text-muted)' }}>
              {t('ws.emptyHint')}
            </p>
          </div>
        ) : (
          <div className="max-w-[760px] divide-y border-y" style={{ borderColor: 'var(--border-subtle)' }}>
            {workspaces.map((ws) => (
              <div
                key={ws.path}
                className="flex items-center justify-between gap-4 py-3.5"
                style={{ borderColor: 'var(--border-subtle)' }}
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-[14px] font-medium" style={{ color: 'var(--text-primary)' }}>
                      {ws.name}
                    </span>
                    <span className="tabular-nums text-[13px]" style={{ color: 'var(--text-muted)' }}>
                      {t('palette.linked', { count: ws.active_skill_count })}
                    </span>
                    {!ws.exists && (
                      <span
                        className="rounded px-1.5 py-0.5 text-[13px] font-medium"
                        style={{
                          backgroundColor: 'var(--status-err-bg)',
                          color: 'var(--status-err)',
                        }}
                      >
                        {t('ws.missing')}
                      </span>
                    )}
                  </div>
                  <div
                    className="font-mono-code mt-0.5 truncate text-[13px]"
                    style={{ color: 'var(--text-muted)' }}
                    title={ws.path}
                  >
                    {ws.path}
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => onInspectWorkspace(ws.path)}
                    className="rounded-md border px-2.5 py-1.5 text-[13px] font-medium transition-colors duration-150"
                    style={{
                      backgroundColor: 'var(--bg-subtle)',
                      borderColor: 'var(--border-strong)',
                      color: 'var(--text-primary)',
                    }}
                  >
                    {t('ws.view')}
                  </button>
                  <button
                    type="button"
                    onClick={() => onReveal(ws.path)}
                    title={t('ws.reveal')}
                    className="rounded-md border p-1.5 transition-colors duration-150"
                    style={{
                      borderColor: 'var(--border-subtle)',
                      color: 'var(--text-secondary)',
                    }}
                  >
                    <FolderOpen className="h-3.5 w-3.5" />
                  </button>
                  <button
                    type="button"
                    onClick={() => onRemoveWorkspace(ws.path)}
                    title={t('ws.unregister')}
                    className="rounded-md border p-1.5 transition-colors duration-150"
                    style={{
                      borderColor: 'var(--border-subtle)',
                      color: 'var(--status-err)',
                    }}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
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
