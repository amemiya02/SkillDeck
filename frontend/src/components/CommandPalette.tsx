import { useEffect, useMemo, useRef, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import {
  Activity,
  FolderKanban,
  Layers,
  Moon,
  Plus,
  Radar,
  Search,
  Settings,
  Sparkles,
  Sun,
  Wrench,
} from 'lucide-react'
import { fuzzyScore } from '@/lib/api'
import { useT } from '@/lib/i18n'
import type { NavSection, SkillView, ThemePreference } from '@/lib/types'

interface CommandPaletteProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  skills: SkillView[]
  theme: ThemePreference
  onSelectSkill: (skillId: string) => void
  onNavigate: (section: NavSection) => void
  onOpenInstall: () => void
  onOpenScaffold: () => void
  onRunDoctorFix: () => void
  onRescan: () => void
  onCycleTheme: () => void
}

interface PaletteItem {
  id: string
  group: string
  label: string
  hint?: string
  keywords: string
  icon: React.ReactNode
  run: () => void
}

export function CommandPalette({
  open,
  onOpenChange,
  skills,
  theme,
  onSelectSkill,
  onNavigate,
  onOpenInstall,
  onOpenScaffold,
  onRunDoctorFix,
  onRescan,
  onCycleTheme,
}: CommandPaletteProps) {
  const { t } = useT()
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (open) {
      setQuery('')
      setActiveIndex(0)
      requestAnimationFrame(() => inputRef.current?.focus())
    }
  }, [open])

  const items = useMemo<PaletteItem[]>(() => {
    const closeAnd = (fn: () => void) => () => {
      onOpenChange(false)
      fn()
    }

    const base: PaletteItem[] = [
      {
        id: 'act:install',
        group: t('palette.actions'),
        label: t('palette.install'),
        hint: '⌘I',
        keywords: 'add install import github repo url folder drop',
        icon: <Plus className="h-4 w-4" />,
        run: closeAnd(onOpenInstall),
      },
      {
        id: 'act:scaffold',
        group: t('palette.actions'),
        label: t('palette.scaffold'),
        hint: '⌘N',
        keywords: 'new create scaffold template author',
        icon: <Sparkles className="h-4 w-4" />,
        run: closeAnd(onOpenScaffold),
      },
      {
        id: 'act:rescan',
        group: t('palette.actions'),
        label: t('palette.rescan'),
        keywords: 'scan discover adopt scattered unmanaged',
        icon: <Radar className="h-4 w-4" />,
        run: closeAnd(() => {
          onNavigate({ kind: 'scattered' })
          onRescan()
        }),
      },
      {
        id: 'act:doctor-fix',
        group: t('palette.actions'),
        label: t('palette.doctorFix'),
        keywords: 'doctor fix repair broken link drift',
        icon: <Wrench className="h-4 w-4" />,
        run: closeAnd(() => {
          onNavigate({ kind: 'doctor' })
          onRunDoctorFix()
        }),
      },
      {
        id: 'act:theme',
        group: t('palette.actions'),
        label: t('palette.switchTheme', { theme: t(`theme.${theme}`) }),
        keywords: 'theme light dark system appearance',
        icon: theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />,
        run: closeAnd(onCycleTheme),
      },
      {
        id: 'nav:all',
        group: t('palette.views'),
        label: t('palette.goAll'),
        keywords: 'all skills list',
        icon: <Layers className="h-4 w-4" />,
        run: closeAnd(() => onNavigate({ kind: 'all' })),
      },
      {
        id: 'nav:scattered',
        group: t('palette.views'),
        label: t('palette.goScattered'),
        keywords: 'scattered unmanaged adopt track',
        icon: <Radar className="h-4 w-4" />,
        run: closeAnd(() => onNavigate({ kind: 'scattered' })),
      },
      {
        id: 'nav:workspaces',
        group: t('palette.views'),
        label: t('palette.goWorkspaces'),
        keywords: 'workspaces projects repos',
        icon: <FolderKanban className="h-4 w-4" />,
        run: closeAnd(() => onNavigate({ kind: 'workspaces' })),
      },
      {
        id: 'nav:doctor',
        group: t('palette.views'),
        label: t('palette.goDoctor'),
        keywords: 'doctor health diagnostics',
        icon: <Activity className="h-4 w-4" />,
        run: closeAnd(() => onNavigate({ kind: 'doctor' })),
      },
      {
        id: 'nav:settings',
        group: t('palette.views'),
        label: t('palette.goSettings'),
        keywords: 'settings preferences manifest store',
        icon: <Settings className="h-4 w-4" />,
        run: closeAnd(() => onNavigate({ kind: 'settings' })),
      },
    ]

    const skillItems: PaletteItem[] = skills.map((sk) => ({
      id: `skill:${sk.id}`,
      group: t('palette.skills'),
      label: sk.name || sk.id,
      hint:
        sk.projections.length > 0
          ? t('palette.linked', { count: sk.projections.length })
          : t(`source.${sk.source_type}`),
      keywords: `${sk.id} ${sk.name} ${sk.description} ${(sk.tags ?? []).join(' ')}`,
      icon: <Layers className="h-4 w-4" />,
      run: closeAnd(() => {
        onNavigate({ kind: 'all' })
        onSelectSkill(sk.id)
      }),
    }))

    return [...base, ...skillItems]
  }, [
    t,
    skills,
    theme,
    onOpenChange,
    onOpenInstall,
    onOpenScaffold,
    onNavigate,
    onRescan,
    onRunDoctorFix,
    onCycleTheme,
    onSelectSkill,
  ])

  const filtered = useMemo(() => {
    const q = query.trim()
    if (!q) return items.slice(0, 14)
    return items
      .map((item) => ({ item, score: fuzzyScore(q, item.label, item.keywords) }))
      .filter((entry) => entry.score > 0)
      .sort((a, b) => b.score - a.score)
      .slice(0, 14)
      .map((entry) => entry.item)
  }, [items, query])

  useEffect(() => {
    setActiveIndex(0)
  }, [query])

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setActiveIndex((i) => (filtered.length > 0 ? (i + 1) % filtered.length : 0))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setActiveIndex((i) =>
        filtered.length > 0 ? (i - 1 + filtered.length) % filtered.length : 0,
      )
    } else if (e.key === 'Enter' && filtered[activeIndex]) {
      e.preventDefault()
      filtered[activeIndex].run()
    }
  }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/35" />
        <Dialog.Content
          onKeyDown={handleKeyDown}
          className="fixed top-[14%] left-1/2 z-50 w-[560px] max-w-[92vw] -translate-x-1/2 overflow-hidden rounded-lg border"
          style={{
            backgroundColor: 'var(--bg-elevated)',
            borderColor: 'var(--border-strong)',
            boxShadow: 'var(--shadow-overlay)',
          }}
        >
          <Dialog.Title className="sr-only">{t('palette.title')}</Dialog.Title>
          <Dialog.Description className="sr-only">
            {t('palette.desc')}
          </Dialog.Description>

          <div
            className="flex items-center gap-2.5 border-b px-3.5 py-2.5"
            style={{ borderColor: 'var(--border-subtle)' }}
          >
            <Search className="h-4 w-4 shrink-0" style={{ color: 'var(--text-muted)' }} />
            <input
              ref={inputRef}
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t('palette.placeholder')}
              className="flex-1 bg-transparent text-[14px] focus:outline-none"
              style={{ color: 'var(--text-primary)' }}
            />
            <kbd
              className="font-mono-code rounded border px-1.5 py-0.5 text-[13px]"
              style={{
                backgroundColor: 'var(--bg-subtle)',
                borderColor: 'var(--border-subtle)',
                color: 'var(--text-muted)',
              }}
            >
              Esc
            </kbd>
          </div>

          <div className="max-h-[360px] overflow-y-auto py-1.5">
            {filtered.length === 0 ? (
              <div className="px-4 py-8 text-center text-[13px]" style={{ color: 'var(--text-muted)' }}>
                {t('palette.empty')}
              </div>
            ) : (
              filtered.map((item, idx) => {
                const active = idx === activeIndex
                return (
                  <button
                    key={item.id}
                    type="button"
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={item.run}
                    className="flex w-full items-center justify-between gap-3 px-3.5 py-2 text-left text-[13px] transition-colors duration-100"
                    style={{
                      backgroundColor: active ? 'var(--bg-selected)' : 'transparent',
                      color: active ? 'var(--accent)' : 'var(--text-primary)',
                    }}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <span
                        className="shrink-0"
                        style={{ color: active ? 'var(--accent)' : 'var(--text-muted)' }}
                      >
                        {item.icon}
                      </span>
                      <span className="truncate font-medium">{item.label}</span>
                    </span>
                    <span className="flex shrink-0 items-center gap-2">
                      <span className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
                        {item.group}
                      </span>
                      {item.hint && (
                        <span
                          className="font-mono-code rounded px-1.5 py-0.5 text-[13px]"
                          style={{
                            backgroundColor: 'var(--bg-subtle)',
                            color: 'var(--text-secondary)',
                          }}
                        >
                          {item.hint}
                        </span>
                      )}
                    </span>
                  </button>
                )
              })
            )}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
