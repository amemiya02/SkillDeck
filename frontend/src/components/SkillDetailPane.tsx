import { useEffect, useMemo, useState } from 'react'
import * as Switch from '@radix-ui/react-switch'
import * as Tabs from '@radix-ui/react-tabs'
import {
  AlertCircle,
  AlertTriangle,
  Check,
  ChevronRight,
  Copy,
  ExternalLink,
  FileCode2,
  Folder,
  FolderOpen,
  RefreshCw,
  Trash2,
} from 'lucide-react'
import { api } from '@/lib/api'
import { highlightCode, inferLanguageFromPath, renderMarkdown } from '@/lib/markdown'
import type {
  AgentView,
  FileNode,
  ProjectionView,
  SkillDetail,
  SkillFileContent,
  WorkspaceView,
} from '@/lib/types'

interface SkillDetailPaneProps {
  detail: SkillDetail | null
  loading: boolean
  agents: AgentView[]
  workspaces: WorkspaceView[]
  busyKeys: Set<string>
  onToggleAgent: (skillId: string, agent: AgentView, enabled: boolean) => void
  onToggleWorkspace: (skillId: string, ws: WorkspaceView, enabled: boolean) => void
  onUpdateSkill: (skillId: string) => void
  onRemoveSkill: (skillId: string) => void
  onOpenEditor: (path: string) => void
  onRevealFinder: (path: string) => void
  onToast: (message: string, tone?: 'ok' | 'error') => void
}

function statusPillInfo(proj?: ProjectionView): {
  label: string
  bg: string
  fg: string
} {
  if (!proj) {
    return { label: 'Off', bg: 'transparent', fg: 'var(--text-muted)' }
  }
  if (proj.status === 'drift') {
    return { label: 'Drift', bg: 'var(--status-warn-bg)', fg: 'var(--status-warn)' }
  }
  if (proj.status === 'broken' || proj.status === 'missing' || proj.status === 'conflict' || proj.status === 'wrong_target') {
    const label =
      proj.status === 'wrong_target'
        ? 'Wrong target'
        : proj.status.charAt(0).toUpperCase() + proj.status.slice(1)
    return { label, bg: 'var(--status-err-bg)', fg: 'var(--status-err)' }
  }
  const modeLabel =
    proj.mode === 'junction' ? 'Junction' : proj.mode === 'copy' ? 'Copy' : 'Symlink'
  return { label: modeLabel, bg: 'var(--status-ok-bg)', fg: 'var(--status-ok)' }
}

export function SkillDetailPane({
  detail,
  loading,
  agents,
  workspaces,
  busyKeys,
  onToggleAgent,
  onToggleWorkspace,
  onUpdateSkill,
  onRemoveSkill,
  onOpenEditor,
  onRevealFinder,
  onToast,
}: SkillDetailPaneProps) {
  const [activeTab, setActiveTab] = useState<'overview' | 'files' | 'actions'>('overview')
  const [selectedFile, setSelectedFile] = useState<string>('SKILL.md')
  const [fileContent, setFileContent] = useState<SkillFileContent | null>(null)
  const [fileLoading, setFileLoading] = useState(false)
  const [confirmRemove, setConfirmRemove] = useState(false)
  const [copiedPath, setCopiedPath] = useState(false)

  useEffect(() => {
    setConfirmRemove(false)
    setSelectedFile('SKILL.md')
    setFileContent(null)
  }, [detail?.id])

  useEffect(() => {
    if (!detail || activeTab !== 'files' || !selectedFile) return
    let cancelled = false
    setFileLoading(true)
    api
      .readSkillFile(detail.id, selectedFile)
      .then((fc) => {
        if (!cancelled) setFileContent(fc)
      })
      .catch((err) => {
        if (!cancelled) onToast(String(err), 'error')
      })
      .finally(() => {
        if (!cancelled) setFileLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [detail?.id, activeTab, selectedFile, onToast])

  const renderedMarkdown = useMemo(
    () => renderMarkdown(detail?.body ?? ''),
    [detail?.body],
  )

  const highlightedFileHTML = useMemo(() => {
    if (!fileContent || fileContent.is_binary) return ''
    return highlightCode(fileContent.content, inferLanguageFromPath(fileContent.rel_path))
  }, [fileContent])

  if (!detail) {
    return (
      <main
        className="flex h-full flex-1 flex-col items-center justify-center px-8 text-center"
        style={{ backgroundColor: 'var(--bg-surface)' }}
      >
        <p className="text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
          {loading ? 'Loading skill...' : 'Select a skill to inspect'}
        </p>
        <p className="mt-1 max-w-[34ch] text-[13px]" style={{ color: 'var(--text-muted)' }}>
          Use arrow keys or j/k to browse, or press Cmd/Ctrl+K to open the command palette.
        </p>
      </main>
    )
  }

  const agentProjMap = new Map(
    detail.projections
      .filter((p) => p.target_type === 'agent')
      .map((p) => [p.target_id, p]),
  )
  const wsProjMap = new Map(
    detail.projections
      .filter((p) => p.target_type === 'workspace')
      .map((p) => [p.target_id, p]),
  )

  const copyDirPath = async () => {
    try {
      await navigator.clipboard.writeText(detail.skill_dir)
      setCopiedPath(true)
      onToast('Copied skill directory path')
      setTimeout(() => setCopiedPath(false), 1500)
    } catch {
      onToast('Clipboard access unavailable', 'error')
    }
  }

  return (
    <main
      className="flex h-full min-w-0 flex-1 flex-col overflow-hidden"
      style={{ backgroundColor: 'var(--bg-surface)' }}
    >
      {/* Top skill header */}
      <header
        className="wails-drag shrink-0 border-b px-6 pt-4 pb-3.5"
        style={{ borderColor: 'var(--border-subtle)' }}
      >
        <div className="flex items-start justify-between gap-4">
          <div className="min-w-0">
            <h2
              className="truncate text-[18px] font-semibold tracking-[-0.02em]"
              style={{ color: 'var(--text-primary)' }}
            >
              {detail.name || detail.id}
            </h2>
            <p className="mt-1 text-[13px]" style={{ color: 'var(--text-secondary)' }}>
              {detail.description || 'No description defined in frontmatter.'}
            </p>
          </div>
          <div className="wails-nodrag flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              onClick={() => onOpenEditor(detail.skill_dir)}
              className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1.5 text-[13px] font-medium transition-colors duration-150"
              style={{
                borderColor: 'var(--border-subtle)',
                backgroundColor: 'var(--bg-subtle)',
                color: 'var(--text-primary)',
              }}
            >
              <ExternalLink className="h-3.5 w-3.5" />
              <span>Edit</span>
            </button>
            <button
              type="button"
              onClick={() => onRevealFinder(detail.skill_dir)}
              className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1.5 text-[13px] font-medium transition-colors duration-150"
              style={{
                borderColor: 'var(--border-subtle)',
                backgroundColor: 'var(--bg-surface)',
                color: 'var(--text-secondary)',
              }}
            >
              <FolderOpen className="h-3.5 w-3.5" />
              <span>Reveal</span>
            </button>
          </div>
        </div>
      </header>

      {/* Sticky Target Distribution Matrix */}
      <section
        className="shrink-0 border-b px-6 py-3"
        style={{
          backgroundColor: 'var(--bg-canvas)',
          borderColor: 'var(--border-subtle)',
        }}
        aria-label="Target distribution matrix"
      >
        <div className="mb-2 flex items-center justify-between">
          <span className="text-[13px] font-medium" style={{ color: 'var(--text-secondary)' }}>
            Target distribution
          </span>
          <span className="tabular-nums text-[13px]" style={{ color: 'var(--text-muted)' }}>
            {detail.projections.length} active
          </span>
        </div>

        <div className="grid grid-cols-2 gap-x-4 gap-y-1.5 xl:grid-cols-3">
          {agents.map((agent) => {
            const proj = agentProjMap.get(agent.id)
            const active = Boolean(proj)
            const busy = busyKeys.has(`${detail.id}:${agent.id}`)
            const st = statusPillInfo(proj)
            return (
              <div
                key={agent.id}
                className="flex items-center justify-between gap-2 rounded-md border px-2.5 py-1.5"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderColor: active ? 'var(--border-strong)' : 'var(--border-subtle)',
                }}
              >
                <div className="min-w-0">
                  <div
                    className="truncate text-[13px] font-medium"
                    style={{ color: 'var(--text-primary)' }}
                  >
                    {agent.display_name}
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <span
                    className="rounded px-1.5 py-0.5 text-[13px] leading-none font-medium"
                    style={{ backgroundColor: st.bg, color: st.fg }}
                    title={proj?.status_message || proj?.target_path}
                  >
                    {st.label}
                  </span>
                  <Switch.Root
                    checked={active}
                    disabled={busy}
                    onCheckedChange={(checked) => onToggleAgent(detail.id, agent, checked)}
                    aria-label={`Toggle ${agent.display_name}`}
                    className="relative inline-flex h-[18px] w-[32px] shrink-0 cursor-pointer items-center rounded-full border transition-colors duration-150 disabled:opacity-50"
                    style={{
                      backgroundColor: active ? 'var(--accent)' : 'var(--bg-subtle)',
                      borderColor: active ? 'var(--accent)' : 'var(--border-strong)',
                    }}
                  >
                    <Switch.Thumb
                      className="block h-3.5 w-3.5 rounded-full bg-white shadow-xs transition-transform duration-150"
                      style={{
                        transform: active ? 'translateX(15px)' : 'translateX(1px)',
                      }}
                    />
                  </Switch.Root>
                </div>
              </div>
            )
          })}

          {workspaces.map((ws) => {
            const proj = wsProjMap.get(ws.path)
            const active = Boolean(proj)
            const busy = busyKeys.has(`${detail.id}:${ws.path}`)
            const st = statusPillInfo(proj)
            return (
              <div
                key={ws.path}
                className="flex items-center justify-between gap-2 rounded-md border px-2.5 py-1.5"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderColor: active ? 'var(--border-strong)' : 'var(--border-subtle)',
                }}
              >
                <div className="min-w-0">
                  <div
                    className="truncate text-[13px] font-medium"
                    style={{ color: 'var(--text-primary)' }}
                    title={ws.path}
                  >
                    {ws.name}
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <span
                    className="rounded px-1.5 py-0.5 text-[13px] leading-none font-medium"
                    style={{ backgroundColor: st.bg, color: st.fg }}
                  >
                    {st.label}
                  </span>
                  <Switch.Root
                    checked={active}
                    disabled={busy}
                    onCheckedChange={(checked) => onToggleWorkspace(detail.id, ws, checked)}
                    aria-label={`Toggle workspace ${ws.name}`}
                    className="relative inline-flex h-[18px] w-[32px] shrink-0 cursor-pointer items-center rounded-full border transition-colors duration-150 disabled:opacity-50"
                    style={{
                      backgroundColor: active ? 'var(--accent)' : 'var(--bg-subtle)',
                      borderColor: active ? 'var(--accent)' : 'var(--border-strong)',
                    }}
                  >
                    <Switch.Thumb
                      className="block h-3.5 w-3.5 rounded-full bg-white shadow-xs transition-transform duration-150"
                      style={{
                        transform: active ? 'translateX(15px)' : 'translateX(1px)',
                      }}
                    />
                  </Switch.Root>
                </div>
              </div>
            )
          })}
        </div>
      </section>

      {/* Tabbed Detail Body */}
      <Tabs.Root
        value={activeTab}
        onValueChange={(v) => setActiveTab(v as 'overview' | 'files' | 'actions')}
        className="flex min-h-0 flex-1 flex-col"
      >
        <Tabs.List
          className="flex shrink-0 items-center gap-1 border-b px-6"
          style={{ borderColor: 'var(--border-subtle)' }}
        >
          {(
            [
              { id: 'overview', label: 'Overview' },
              { id: 'files', label: `Files (${countFiles(detail.files)})` },
              { id: 'actions', label: 'Actions' },
            ] as const
          ).map((tab) => {
            const active = activeTab === tab.id
            return (
              <Tabs.Trigger
                key={tab.id}
                value={tab.id}
                className="relative cursor-pointer px-3 py-2.5 text-[13px] font-medium transition-colors duration-150"
                style={{
                  color: active ? 'var(--text-primary)' : 'var(--text-muted)',
                }}
              >
                {tab.label}
                {active && (
                  <span
                    className="absolute right-0 bottom-0 left-0 h-[2px]"
                    style={{ backgroundColor: 'var(--accent)' }}
                  />
                )}
              </Tabs.Trigger>
            )
          })}
        </Tabs.List>

        {/* Overview Tab */}
        <Tabs.Content value="overview" className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          {/* Structured frontmatter metadata grid */}
          <dl
            className="mb-5 grid grid-cols-2 gap-x-6 gap-y-2 border-b pb-4 text-[13px] sm:grid-cols-3"
            style={{ borderColor: 'var(--border-subtle)' }}
          >
            <MetaField label="Identifier" value={detail.id} mono />
            <MetaField label="Source" value={detail.source_type} />
            <MetaField label="Version" value={detail.version || 'Unversioned'} />
            {detail.license && <MetaField label="License" value={detail.license} />}
            {detail.author && <MetaField label="Author" value={detail.author} />}
            {detail.frontmatter.allowed_tools && (
              <MetaField label="Allowed tools" value={detail.frontmatter.allowed_tools} mono />
            )}
            <div className="col-span-2 sm:col-span-3">
              <dt className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
                Directory
              </dt>
              <dd className="mt-0.5 flex items-center gap-2">
                <code
                  className="font-mono-code truncate text-[13px]"
                  style={{ color: 'var(--text-primary)' }}
                >
                  {detail.skill_dir}
                </code>
                <button
                  type="button"
                  onClick={copyDirPath}
                  className="shrink-0 rounded p-1 transition-colors duration-150 hover:opacity-80"
                  style={{ color: 'var(--text-muted)' }}
                  title="Copy path"
                >
                  {copiedPath ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                </button>
              </dd>
            </div>
          </dl>

          {/* Validation findings if present */}
          {detail.issues.length > 0 && (
            <div
              className="mb-5 space-y-1.5 rounded-md border p-3"
              style={{
                backgroundColor: 'var(--bg-canvas)',
                borderColor: 'var(--border-subtle)',
              }}
            >
              <div className="text-[13px] font-medium" style={{ color: 'var(--text-primary)' }}>
                Frontmatter checks ({detail.issues.length})
              </div>
              {detail.issues.map((iss, idx) => (
                <div key={`${iss.code}-${idx}`} className="flex items-start gap-2 text-[13px]">
                  {iss.severity === 'error' ? (
                    <AlertCircle
                      className="mt-0.5 h-3.5 w-3.5 shrink-0"
                      style={{ color: 'var(--status-err)' }}
                    />
                  ) : (
                    <AlertTriangle
                      className="mt-0.5 h-3.5 w-3.5 shrink-0"
                      style={{ color: 'var(--status-warn)' }}
                    />
                  )}
                  <span style={{ color: 'var(--text-secondary)' }}>{iss.message}</span>
                </div>
              ))}
            </div>
          )}

          {/* Rendered SKILL.md */}
          {renderedMarkdown ? (
            <article
              className="skill-prose"
              dangerouslySetInnerHTML={{ __html: renderedMarkdown }}
            />
          ) : (
            <p className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
              No markdown instructions found after frontmatter.
            </p>
          )}
        </Tabs.Content>

        {/* Files Tab */}
        <Tabs.Content value="files" className="flex min-h-0 flex-1 overflow-hidden">
          <div
            className="w-[220px] shrink-0 overflow-y-auto border-r p-2.5"
            style={{
              backgroundColor: 'var(--bg-canvas)',
              borderColor: 'var(--border-subtle)',
            }}
          >
            <FileTree
              nodes={detail.files}
              selectedPath={selectedFile}
              onSelect={setSelectedFile}
            />
          </div>
          <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
            <div
              className="flex shrink-0 items-center justify-between border-b px-4 py-2 text-[13px]"
              style={{ borderColor: 'var(--border-subtle)' }}
            >
              <span className="font-mono-code truncate" style={{ color: 'var(--text-primary)' }}>
                {selectedFile}
              </span>
              {fileContent && (
                <span className="tabular-nums text-[13px]" style={{ color: 'var(--text-muted)' }}>
                  {formatBytes(fileContent.size)}
                </span>
              )}
            </div>
            <div
              className="min-h-0 flex-1 overflow-auto p-4"
              style={{ backgroundColor: 'var(--code-bg)' }}
            >
              {fileLoading ? (
                <p className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
                  Loading file...
                </p>
              ) : fileContent?.is_binary ? (
                <p className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
                  Binary file preview is not shown. Reveal in file manager to inspect it.
                </p>
              ) : (
                <pre className="font-mono-code m-0 text-[13px] leading-[1.6]">
                  <code dangerouslySetInnerHTML={{ __html: highlightedFileHTML }} />
                </pre>
              )}
            </div>
          </div>
        </Tabs.Content>

        {/* Actions Tab */}
        <Tabs.Content value="actions" className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          <div className="max-w-[540px] divide-y" style={{ borderColor: 'var(--border-subtle)' }}>
            <ActionRow
              title="Open in editor"
              description="Launch your default code editor on this skill directory."
              buttonLabel="Open editor"
              onClick={() => onOpenEditor(detail.skill_dir)}
            />
            <ActionRow
              title="Reveal in file manager"
              description="Show the backing skill folder in Finder, Explorer, or file browser."
              buttonLabel="Reveal folder"
              onClick={() => onRevealFinder(detail.skill_dir)}
            />
            {detail.source_type === 'git' && detail.source_url && (
              <ActionRow
                title="Pull latest upstream revision"
                description={`Re-fetch ${detail.source_url} and sync any copy projections.`}
                buttonLabel={busyKeys.has(`update:${detail.id}`) ? 'Updating...' : 'Update skill'}
                disabled={busyKeys.has(`update:${detail.id}`)}
                icon={<RefreshCw className="h-3.5 w-3.5" />}
                onClick={() => onUpdateSkill(detail.id)}
              />
            )}
            <div className="flex items-center justify-between gap-4 py-4">
              <div>
                <div className="text-[14px] font-medium" style={{ color: 'var(--text-primary)' }}>
                  Remove from SkillX
                </div>
                <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
                  {detail.source_type === 'local-tracked'
                    ? 'Removes projections and manifest tracking. Original files stay untouched.'
                    : 'Unlinks all targets and removes this skill from the canonical store.'}
                </p>
              </div>
              {confirmRemove ? (
                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => setConfirmRemove(false)}
                    className="rounded-md border px-2.5 py-1.5 text-[13px] font-medium transition-colors duration-150"
                    style={{ borderColor: 'var(--border-strong)', color: 'var(--text-secondary)' }}
                  >
                    Cancel
                  </button>
                  <button
                    type="button"
                    onClick={() => onRemoveSkill(detail.id)}
                    className="inline-flex items-center gap-1.5 rounded-md px-2.5 py-1.5 text-[13px] font-medium text-white transition-colors duration-150"
                    style={{ backgroundColor: 'var(--status-err)' }}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    <span>Confirm remove</span>
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirmRemove(true)}
                  className="inline-flex shrink-0 items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150"
                  style={{
                    borderColor: 'var(--status-err)',
                    color: 'var(--status-err)',
                  }}
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  <span>Uninstall</span>
                </button>
              )}
            </div>
          </div>
        </Tabs.Content>
      </Tabs.Root>
    </main>
  )
}

function MetaField({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="min-w-0">
      <dt className="text-[13px]" style={{ color: 'var(--text-muted)' }}>
        {label}
      </dt>
      <dd
        className={`mt-0.5 truncate text-[13px] font-medium ${mono ? 'font-mono-code' : ''}`}
        style={{ color: 'var(--text-primary)' }}
        title={value}
      >
        {value}
      </dd>
    </div>
  )
}

function ActionRow({
  title,
  description,
  buttonLabel,
  icon,
  disabled,
  onClick,
}: {
  title: string
  description: string
  buttonLabel: string
  icon?: React.ReactNode
  disabled?: boolean
  onClick: () => void
}) {
  return (
    <div className="flex items-center justify-between gap-4 py-4 first:pt-0">
      <div>
        <div className="text-[14px] font-medium" style={{ color: 'var(--text-primary)' }}>
          {title}
        </div>
        <p className="mt-0.5 text-[13px]" style={{ color: 'var(--text-muted)' }}>
          {description}
        </p>
      </div>
      <button
        type="button"
        disabled={disabled}
        onClick={onClick}
        className="inline-flex shrink-0 items-center gap-1.5 rounded-md border px-3 py-1.5 text-[13px] font-medium transition-colors duration-150 disabled:opacity-50"
        style={{
          backgroundColor: 'var(--bg-subtle)',
          borderColor: 'var(--border-strong)',
          color: 'var(--text-primary)',
        }}
      >
        {icon}
        <span>{buttonLabel}</span>
      </button>
    </div>
  )
}

function FileTree({
  nodes,
  selectedPath,
  onSelect,
  depth = 0,
}: {
  nodes: FileNode[]
  selectedPath: string
  onSelect: (rel: string) => void
  depth?: number
}) {
  return (
    <ul className="space-y-0.5">
      {nodes.map((node) => (
        <FileTreeRow
          key={node.rel_path}
          node={node}
          selectedPath={selectedPath}
          onSelect={onSelect}
          depth={depth}
        />
      ))}
    </ul>
  )
}

function FileTreeRow({
  node,
  selectedPath,
  onSelect,
  depth,
}: {
  node: FileNode
  selectedPath: string
  onSelect: (rel: string) => void
  depth: number
}) {
  const [open, setOpen] = useState(true)
  const active = !node.is_dir && selectedPath === node.rel_path

  if (node.is_dir) {
    return (
      <li>
        <button
          type="button"
          onClick={() => setOpen((o) => !o)}
          className="flex w-full items-center gap-1.5 rounded px-2 py-1 text-left text-[13px] transition-colors duration-150"
          style={{ paddingLeft: `${8 + depth * 12}px`, color: 'var(--text-secondary)' }}
        >
          <ChevronRight
            className="h-3.5 w-3.5 shrink-0 transition-transform duration-150"
            style={{ transform: open ? 'rotate(90deg)' : 'rotate(0deg)' }}
          />
          <Folder className="h-3.5 w-3.5 shrink-0" style={{ color: 'var(--text-muted)' }} />
          <span className="truncate">{node.name}</span>
        </button>
        {open && node.children && node.children.length > 0 && (
          <FileTree
            nodes={node.children}
            selectedPath={selectedPath}
            onSelect={onSelect}
            depth={depth + 1}
          />
        )}
      </li>
    )
  }

  return (
    <li>
      <button
        type="button"
        onClick={() => onSelect(node.rel_path)}
        className="flex w-full items-center gap-1.5 rounded px-2 py-1 text-left text-[13px] transition-colors duration-150"
        style={{
          paddingLeft: `${22 + depth * 12}px`,
          backgroundColor: active ? 'var(--bg-selected)' : 'transparent',
          color: active ? 'var(--accent)' : 'var(--text-primary)',
          fontWeight: active ? 500 : 400,
        }}
      >
        <FileCode2 className="h-3.5 w-3.5 shrink-0" />
        <span className="truncate">{node.name}</span>
      </button>
    </li>
  )
}

function countFiles(nodes: FileNode[]): number {
  let n = 0
  for (const node of nodes) {
    if (node.is_dir) {
      n += countFiles(node.children ?? [])
    } else {
      n += 1
    }
  }
  return n
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}
