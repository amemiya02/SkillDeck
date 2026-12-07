import { AGENT_MARK_PATHS } from './agentMarks'

// Fixed band order: every projection band draws agents in this order so columns line up row to row.
export const BUILTIN_AGENT_ORDER = ['claude-code', 'cursor', 'codex', 'gemini-cli', 'opencode', 'copilot']

const SHORT_LABELS: Record<string, string> = {
  'claude-code': 'Claude',
  cursor: 'Cursor',
  codex: 'Codex',
  'gemini-cli': 'Gemini',
  opencode: 'OpenCode',
  copilot: 'Copilot',
}

export function shortAgentLabel(id: string, displayName: string): string {
  return SHORT_LABELS[id] ?? displayName
}

/** The agent's system hue (CSS color). Custom agents share one neutral hue. */
export function agentHue(id: string): string {
  return BUILTIN_AGENT_ORDER.includes(id) ? `var(--agent-${id})` : 'var(--agent-custom)'
}

// Original SkillDeck glyph for Codex: a ring opened on the right with a prompt block inside.
const CODEX_GLYPH =
  'M12 2.5a9.5 9.5 0 1 0 8.23 14.25l-2.6-1.5A6.5 6.5 0 1 1 17.63 8.75l2.6-1.5A9.5 9.5 0 0 0 12 2.5Zm-1.5 6v7h3v-7Z'

interface AgentMarkProps {
  id: string
  displayName: string
  /** Outer chip size in px. */
  size?: number
}

/** Agent brand mark drawn in the agent's hue on a tint of the same hue. */
export function AgentMark({ id, displayName, size = 20 }: AgentMarkProps) {
  const hue = agentHue(id)
  const path = id === 'codex' ? CODEX_GLYPH : AGENT_MARK_PATHS[id]
  const glyph = Math.round(size * 0.62)
  return (
    <span
      aria-hidden="true"
      className="inline-flex shrink-0 items-center justify-center rounded-[5px]"
      style={{
        width: size,
        height: size,
        color: hue,
        backgroundColor: `color-mix(in srgb, ${hue} 15%, transparent)`,
      }}
    >
      {path ? (
        <svg width={glyph} height={glyph} viewBox="0 0 24 24" fill="currentColor">
          <path d={path} />
        </svg>
      ) : (
        <span className="text-[11px] leading-none font-semibold">
          {displayName.slice(0, 1).toUpperCase()}
        </span>
      )}
    </span>
  )
}
