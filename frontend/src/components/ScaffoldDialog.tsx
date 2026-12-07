import { useEffect, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import { Check, Sparkles, X } from 'lucide-react'
import { api } from '@/lib/api'
import { useT } from '@/lib/i18n'
import type { AgentView } from '@/lib/types'

interface ScaffoldDialogProps {
  open: boolean
  agents: AgentView[]
  onOpenChange: (open: boolean) => void
  onCreated: (skillId: string) => void
}

export function ScaffoldDialog({ open, agents, onOpenChange, onCreated }: ScaffoldDialogProps) {
  const { t } = useT()
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [tagsRaw, setTagsRaw] = useState('')
  const [targets, setTargets] = useState<string[]>([])
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    setName('')
    setDescription('')
    setTagsRaw('')
    setError(null)
    setTargets(agents.filter((a) => a.installed).map((a) => a.id))
  }, [open, agents])

  const toggleTarget = (id: string) => {
    setTargets((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    setSubmitting(true)
    setError(null)
    try {
      const tags = tagsRaw
        .split(',')
        .map((t) => t.trim())
        .filter(Boolean)
      const created = await api.scaffoldSkill({
        name: name.trim(),
        description: description.trim(),
        tags,
        targets,
      })
      onCreated(created.id)
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/35" />
        <Dialog.Content
          className="fixed top-1/2 left-1/2 z-50 w-[520px] max-w-[92vw] -translate-x-1/2 -translate-y-1/2 overflow-hidden rounded-lg border"
          style={{
            backgroundColor: 'var(--bg-elevated)',
            borderColor: 'var(--border-strong)',
            boxShadow: 'var(--shadow-overlay)',
          }}
        >
          <div
            className="flex items-center justify-between border-b px-5 py-3.5"
            style={{ borderColor: 'var(--border-subtle)' }}
          >
            <div>
              <Dialog.Title
                className="text-[16px] font-semibold tracking-[-0.02em]"
                style={{ color: 'var(--text-primary)' }}
              >
                {t('scaf.title')}
              </Dialog.Title>
              <Dialog.Description className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
                {t('scaf.desc')}
              </Dialog.Description>
            </div>
            <Dialog.Close
              aria-label={t('common.close')}
              className="rounded p-1 transition-colors duration-150"
              style={{ color: 'var(--text-muted)' }}
            >
              <X className="h-4 w-4" />
            </Dialog.Close>
          </div>

          <form onSubmit={handleSubmit}>
            <div className="space-y-3.5 p-5">
              <div>
                <label
                  htmlFor="scaffold-name"
                  className="mb-1 block text-[13px] font-medium"
                  style={{ color: 'var(--text-primary)' }}
                >
                  {t('scaf.name')}
                </label>
                <input
                  id="scaffold-name"
                  type="text"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="postgres-query-audit"
                  className="w-full rounded-md border px-3 py-1.5 text-[13px]"
                  style={{
                    backgroundColor: 'var(--bg-subtle)',
                    borderColor: 'var(--border-subtle)',
                    color: 'var(--text-primary)',
                  }}
                />
              </div>

              <div>
                <label
                  htmlFor="scaffold-desc"
                  className="mb-1 block text-[13px] font-medium"
                  style={{ color: 'var(--text-primary)' }}
                >
                  {t('scaf.description')}
                </label>
                <textarea
                  id="scaffold-desc"
                  rows={2}
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder={t('scaf.descPlaceholder')}
                  className="w-full rounded-md border px-3 py-1.5 text-[13px]"
                  style={{
                    backgroundColor: 'var(--bg-subtle)',
                    borderColor: 'var(--border-subtle)',
                    color: 'var(--text-primary)',
                  }}
                />
              </div>

              <div>
                <label
                  htmlFor="scaffold-tags"
                  className="mb-1 block text-[13px] font-medium"
                  style={{ color: 'var(--text-primary)' }}
                >
                  {t('scaf.tags')}
                </label>
                <input
                  id="scaffold-tags"
                  type="text"
                  value={tagsRaw}
                  onChange={(e) => setTagsRaw(e.target.value)}
                  placeholder="sql, postgres, performance"
                  className="w-full rounded-md border px-3 py-1.5 text-[13px]"
                  style={{
                    backgroundColor: 'var(--bg-subtle)',
                    borderColor: 'var(--border-subtle)',
                    color: 'var(--text-primary)',
                  }}
                />
              </div>

              <div>
                <div
                  className="mb-1.5 text-[13px] font-medium"
                  style={{ color: 'var(--text-primary)' }}
                >
                  {t('scaf.enable')}
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {agents.map((agent) => {
                    const active = targets.includes(agent.id)
                    return (
                      <button
                        key={agent.id}
                        type="button"
                        onClick={() => toggleTarget(agent.id)}
                        className="inline-flex items-center gap-1 rounded-md border px-2.5 py-1 text-[13px] font-medium transition-colors duration-150"
                        style={
                          active
                            ? {
                                backgroundColor: 'var(--accent-soft)',
                                borderColor: 'var(--accent-border)',
                                color: 'var(--accent)',
                              }
                            : {
                                backgroundColor: 'var(--bg-surface)',
                                borderColor: 'var(--border-subtle)',
                                color: 'var(--text-secondary)',
                              }
                        }
                      >
                        {active && <Check className="h-3.5 w-3.5" />}
                        <span>{agent.display_name}</span>
                      </button>
                    )
                  })}
                </div>
              </div>

              {error && (
                <div
                  className="rounded-md border px-3 py-2 text-[13px]"
                  style={{
                    backgroundColor: 'var(--status-err-bg)',
                    borderColor: 'var(--status-err)',
                    color: 'var(--status-err)',
                  }}
                >
                  {error}
                </div>
              )}
            </div>

            <div
              className="flex items-center justify-end gap-2 border-t px-5 py-3"
              style={{ backgroundColor: 'var(--bg-canvas)', borderColor: 'var(--border-subtle)' }}
            >
              <Dialog.Close
                className="rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderColor: 'var(--border-strong)',
                  color: 'var(--text-secondary)',
                }}
              >
                {t('common.cancel')}
              </Dialog.Close>
              <button
                type="submit"
                disabled={submitting || !name.trim()}
                className="inline-flex items-center gap-1.5 rounded-md px-3.5 py-1.5 text-[13px] font-medium text-[var(--on-accent)] transition-colors duration-150 disabled:opacity-50"
                style={{ backgroundColor: 'var(--accent)' }}
              >
                <Sparkles className="h-3.5 w-3.5" />
                <span>{submitting ? t('scaf.creating') : t('scaf.create')}</span>
              </button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
