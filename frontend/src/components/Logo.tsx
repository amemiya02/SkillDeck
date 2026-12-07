// SkillDeck mark: one deck of skills fanned out to agents. The back cards carry agent hues, the
// front card is the canonical copy. Same geometry as the app icon (cmd/desktop/appicon.svg), cropped
// to its 824px tile; the icon's text lines are dropped because they blur below 32px.
export function LogoMark({ size = 22 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="100 100 824 824" aria-hidden="true">
      <rect x="100" y="100" width="824" height="824" rx="185" fill="var(--logo-ground)" />
      <rect x="347" y="262" width="330" height="440" rx="56" fill="var(--agent-claude-code)" transform="rotate(-22 512 772)" />
      <rect x="347" y="262" width="330" height="440" rx="56" fill="var(--agent-gemini-cli)" transform="rotate(22 512 772)" />
      <rect x="347" y="262" width="330" height="440" rx="56" fill="var(--logo-core)" />
      <rect x="407" y="332" width="210" height="44" rx="22" fill="var(--agent-codex)" />
    </svg>
  )
}
