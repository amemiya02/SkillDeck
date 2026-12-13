// SkillDeck mark (Forward Fan): one canonical 45°-chamfered skill card fanning forward at
// 0° / 15° / 30° across crisp negative-space channels. Uses the dedicated small-size optical cut
// (22u channels on a 256×256 grid) so all three blades stay razor-sharp at 16–24px in the sidebar.
export function LogoMark({ size = 22 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 256 256" aria-hidden="true">
      <path
        fill="var(--logo-card-1)"
        d="M 17.38 32 A 8 8 0 0 1 25.38 24 L 71.38 24 L 99.38 52 L 99.38 224 A 8 8 0 0 1 91.38 232 L 25.38 232 A 8 8 0 0 1 17.38 224 Z"
      />
      <path
        fill="var(--logo-card-2)"
        d="M 121.38 47.23 L 174.97 61.59 A 8 8 0 0 1 180.63 71.38 L 141.81 216.27 A 8 8 0 0 1 132.01 221.93 L 121.38 219.08 Z"
      />
      <path
        fill="var(--logo-card-3)"
        d="M 200.46 82.38 L 238.82 104.52 A 8 8 0 0 1 241.75 115.45 L 185.75 212.45 A 8 8 0 0 1 174.82 215.38 L 166.16 210.38 Z"
      />
    </svg>
  )
}
