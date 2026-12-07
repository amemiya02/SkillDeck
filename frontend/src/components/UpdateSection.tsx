import { useEffect, useState } from 'react'
import { Download, RefreshCw, RotateCw } from 'lucide-react'
import { api } from '@/lib/api'
import { useT } from '@/lib/i18n'
import type { UpdateInfo } from '@/lib/types'

type Phase = 'idle' | 'checking' | 'installing' | 'installed' | 'error'

/** Settings → Updates: check GitHub Releases, install the verified build, restart into it. */
export function UpdateSection() {
  const { t } = useT()
  const [version, setVersion] = useState('')
  const [info, setInfo] = useState<UpdateInfo | null>(null)
  const [phase, setPhase] = useState<Phase>('idle')
  const [error, setError] = useState('')

  const check = async () => {
    setPhase('checking')
    setError('')
    try {
      setInfo(await api.checkForUpdate())
      setPhase('idle')
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
      setPhase('error')
    }
  }

  useEffect(() => {
    void api.appVersion().then(setVersion).catch(() => {})
    void check()
  }, [])

  const install = async () => {
    setPhase('installing')
    setError('')
    try {
      setInfo(await api.installUpdate())
      setPhase('installed')
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
      setPhase('error')
    }
  }

  const restart = async () => {
    try {
      await api.restartApp()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
      setPhase('error')
    }
  }

  const status =
    phase === 'checking'
      ? t('upd.checking')
      : phase === 'installing'
        ? t('upd.installing', { version: info?.latest ?? '' })
        : phase === 'installed'
          ? t('upd.installed', { version: info?.latest ?? '' })
          : info?.available
            ? t('upd.available', { version: info.latest })
            : info
              ? t('upd.latest')
              : ''

  const secondary = {
    backgroundColor: 'var(--bg-subtle)',
    borderColor: 'var(--border-strong)',
    color: 'var(--text-primary)',
  }

  return (
    <section className="pb-5">
      <h2 className="text-[14px] font-semibold" style={{ color: 'var(--text-primary)' }}>
        {t('upd.title')}
      </h2>
      <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
        {t('upd.subtitle', { version: version || '—' })}
      </p>

      <div className="mt-3 flex flex-wrap items-center gap-2">
        {phase === 'installed' ? (
          <button
            type="button"
            onClick={() => void restart()}
            className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-[var(--on-accent)]"
            style={{ backgroundColor: 'var(--accent)' }}
          >
            <RotateCw className="h-3.5 w-3.5" />
            <span>{t('upd.restart')}</span>
          </button>
        ) : info?.available && info.can_install ? (
          <button
            type="button"
            disabled={phase === 'installing'}
            onClick={() => void install()}
            className="inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-[13px] font-medium text-[var(--on-accent)] disabled:opacity-50"
            style={{ backgroundColor: 'var(--accent)' }}
          >
            <Download className="h-3.5 w-3.5" />
            <span>{t('upd.install', { version: info.latest })}</span>
          </button>
        ) : null}
        <button
          type="button"
          disabled={phase === 'checking' || phase === 'installing'}
          onClick={() => void check()}
          className="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium disabled:opacity-50"
          style={secondary}
        >
          <RefreshCw className={`h-3.5 w-3.5 ${phase === 'checking' ? 'animate-spin' : ''}`} />
          <span>{t('upd.check')}</span>
        </button>
        {info?.available && info.url && (
          <a
            href={info.url}
            target="_blank"
            rel="noreferrer"
            className="text-[13px] font-medium"
            style={{ color: 'var(--accent)' }}
          >
            {t('upd.notes')}
          </a>
        )}
      </div>

      {status && (
        <p className="mt-2 text-[13px]" style={{ color: 'var(--text-secondary)' }} aria-live="polite">
          {status}
        </p>
      )}
      {info?.available && !info.can_install && phase !== 'installed' && (
        <p className="mt-1 text-[13px]" style={{ color: 'var(--text-muted)' }}>
          {t('upd.cannotInstall')}
        </p>
      )}
      {error && (
        <p className="mt-1 text-[13px]" style={{ color: 'var(--status-err)' }}>
          {error}
        </p>
      )}
    </section>
  )
}
