import { useEffect, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import { Check, Download, FolderOpen, GitBranch, Loader2, X } from 'lucide-react'
import { api, isWailsDesktop } from '@/lib/api'
import { useT } from '@/lib/i18n'
import type { AddPreviewDTO, AgentView } from '@/lib/types'

interface InstallDialogProps {
  open: boolean
  initialSource?: string
  agents: AgentView[]
  onOpenChange: (open: boolean) => void
  onInstalled: (count: number) => void
  onError: (message: string) => void
}

export function InstallDialog({
  open,
  initialSource = '',
  agents,
  onOpenChange,
  onInstalled,
  onError,
}: InstallDialogProps) {
  const { t } = useT()
  const [source, setSource] = useState(initialSource)
  const [preview, setPreview] = useState<AddPreviewDTO | null>(null)
  const [selectedSkillIds, setSelectedSkillIds] = useState<string[]>([])
  const [selectedTargets, setSelectedTargets] = useState<string[]>([])
  const [overwrite, setOverwrite] = useState(false)
  const [loadingPreview, setLoadingPreview] = useState(false)
  const [installing, setInstalling] = useState(false)
  const [localError, setLocalError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    setLocalError(null)
    setPreview(null)
    setOverwrite(false)
    setSource(initialSource)
    setSelectedTargets(agents.filter((a) => a.installed).map((a) => a.id))

    if (initialSource.trim()) {
      void runPreview(initialSource.trim())
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialSource])

  const runPreview = async (raw: string) => {
    const trimmed = raw.trim()
    if (!trimmed) return
    setLoadingPreview(true)
    setLocalError(null)
    setPreview(null)
    try {
      const dto = await api.previewAdd(trimmed)
      setPreview(dto)
      setSelectedSkillIds(dto.candidates.map((c) => c.id))
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : String(err))
    } finally {
      setLoadingPreview(false)
    }
  }

  const handleBrowseFolder = async () => {
    const picked = await api.pickDirectory(t('inst.pick'))
    if (picked) {
      setSource(picked)
      void runPreview(picked)
    }
  }

  const toggleSkill = (id: string) => {
    setSelectedSkillIds((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id],
    )
  }

  const toggleTarget = (agentId: string) => {
    setSelectedTargets((prev) =>
      prev.includes(agentId) ? prev.filter((item) => item !== agentId) : [...prev, agentId],
    )
  }

  const handleInstall = async () => {
    if (!preview || selectedSkillIds.length === 0) return
    setInstalling(true)
    setLocalError(null)
    try {
      const res = await api.installSource({
        source: source.trim(),
        selectedIds: selectedSkillIds,
        targets: selectedTargets,
        overwrite,
      })
      onInstalled(res.installed.length)
      onOpenChange(false)
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err)
      setLocalError(msg)
      onError(msg)
    } finally {
      setInstalling(false)
    }
  }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/35" />
        <Dialog.Content
          className="fixed top-1/2 left-1/2 z-50 w-[620px] max-w-[94vw] -translate-x-1/2 -translate-y-1/2 overflow-hidden rounded-lg border"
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
                {t('inst.title')}
              </Dialog.Title>
              <Dialog.Description className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
                {t('inst.desc')}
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

          <div className="space-y-4 p-5">
            {/* Source input row */}
            <form
              onSubmit={(e) => {
                e.preventDefault()
                void runPreview(source)
              }}
              className="flex items-center gap-2"
            >
              <input
                type="text"
                value={source}
                onChange={(e) => setSource(e.target.value)}
                placeholder={t('inst.placeholder')}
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
                  onClick={handleBrowseFolder}
                  title={t('inst.chooseFolder')}
                  className="inline-flex items-center gap-1 rounded-md border px-2.5 py-1.5 text-[13px] font-medium transition-colors duration-150"
                  style={{
                    backgroundColor: 'var(--bg-subtle)',
                    borderColor: 'var(--border-strong)',
                    color: 'var(--text-primary)',
                  }}
                >
                  <FolderOpen className="h-3.5 w-3.5" />
                  <span>{t('inst.folder')}</span>
                </button>
              )}
              <button
                type="submit"
                disabled={loadingPreview || !source.trim()}
                className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderColor: 'var(--border-strong)',
                  color: 'var(--text-primary)',
                }}
              >
                {loadingPreview ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <GitBranch className="h-3.5 w-3.5" />
                )}
                <span>{t('inst.inspect')}</span>
              </button>
            </form>

            {localError && (
              <div
                className="rounded-md border px-3 py-2 text-[13px]"
                style={{
                  backgroundColor: 'var(--status-err-bg)',
                  borderColor: 'var(--status-err)',
                  color: 'var(--status-err)',
                }}
              >
                {localError}
              </div>
            )}

            {/* Preview candidates */}
            {preview && (
              <div className="space-y-4">
                <div>
                  <div className="mb-2 flex items-center justify-between text-[13px]">
                    <span className="font-medium" style={{ color: 'var(--text-primary)' }}>
                      {t('inst.discovered', { count: preview.candidates.length })}
                    </span>
                    <span className="font-mono-code" style={{ color: 'var(--text-muted)' }}>
                      {t('inst.via', { method: preview.method })}
                    </span>
                  </div>
                  <div
                    className="max-h-[200px] divide-y overflow-y-auto rounded-md border"
                    style={{
                      backgroundColor: 'var(--bg-canvas)',
                      borderColor: 'var(--border-subtle)',
                    }}
                  >
                    {preview.candidates.map((cand) => {
                      const checked = selectedSkillIds.includes(cand.id)
                      return (
                        <label
                          key={cand.id}
                          className="flex cursor-pointer items-start gap-2.5 px-3 py-2.5"
                          style={{ borderColor: 'var(--border-subtle)' }}
                        >
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleSkill(cand.id)}
                            className="mt-0.5 h-4 w-4 accent-[var(--accent)]"
                          />
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-2">
                              <span
                                className="text-[13px] font-medium"
                                style={{ color: 'var(--text-primary)' }}
                              >
                                {cand.name}
                              </span>
                              <span
                                className="font-mono-code text-[13px]"
                                style={{ color: 'var(--text-muted)' }}
                              >
                                {cand.rel_path}
                              </span>
                              {cand.already_installed && (
                                <span
                                  className="rounded px-1.5 py-0.5 text-[13px] font-medium"
                                  style={{
                                    backgroundColor: 'var(--status-warn-bg)',
                                    color: 'var(--status-warn)',
                                  }}
                                >
                                  {t('inst.already')}
                                </span>
                              )}
                            </div>
                            {cand.description && (
                              <p
                                className="mt-0.5 line-clamp-1 text-[13px]"
                                style={{ color: 'var(--text-secondary)' }}
                              >
                                {cand.description}
                              </p>
                            )}
                          </div>
                        </label>
                      )
                    })}
                  </div>
                </div>

                {/* Target agents selector */}
                <div>
                  <div
                    className="mb-2 text-[13px] font-medium"
                    style={{ color: 'var(--text-primary)' }}
                  >
                    {t('inst.enable')}
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {agents.map((agent) => {
                      const active = selectedTargets.includes(agent.id)
                      return (
                        <button
                          key={agent.id}
                          type="button"
                          onClick={() => toggleTarget(agent.id)}
                          className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-[13px] font-medium transition-colors duration-150"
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

                {preview.candidates.some((c) => c.already_installed) && (
                  <label className="flex cursor-pointer items-center gap-2 text-[13px]">
                    <input
                      type="checkbox"
                      checked={overwrite}
                      onChange={(e) => setOverwrite(e.target.checked)}
                      className="h-4 w-4 accent-[var(--accent)]"
                    />
                    <span style={{ color: 'var(--text-secondary)' }}>
                      {t('inst.overwrite')}
                    </span>
                  </label>
                )}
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
              type="button"
              disabled={!preview || selectedSkillIds.length === 0 || installing}
              onClick={handleInstall}
              className="inline-flex items-center gap-1.5 rounded-md px-3.5 py-1.5 text-[13px] font-medium text-[var(--on-accent)] transition-colors duration-150 disabled:opacity-50"
              style={{ backgroundColor: 'var(--accent)' }}
            >
              {installing ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <Download className="h-3.5 w-3.5" />
              )}
              <span>
                {installing
                  ? t('inst.installing')
                  : selectedSkillIds.length
                    ? t('inst.installN', { count: selectedSkillIds.length })
                    : t('inst.title')}
              </span>
            </button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
