// Display-only path shortening: the user's home folder is shown as "~", like Finder and most CLIs.
let userHome = ''

/** Derive the user's home from the SkillDeck home (<home>/.skilldeck) once the snapshot loads. */
export function setHomeFromSkillDeckHome(skilldeckHome: string) {
  const m = skilldeckHome.match(/^(.*)[\\/]\.skilldeck[\\/]?$/)
  userHome = m ? m[1] : ''
}

export function displayPath(p: string | undefined): string {
  if (!p) return ''
  if (userHome && (p === userHome || p.startsWith(userHome + '/') || p.startsWith(userHome + '\\'))) {
    return '~' + p.slice(userHome.length)
  }
  return p
}

export function baseName(p: string | undefined): string {
  return p ? (p.split(/[\\/]/).filter(Boolean).pop() ?? p) : ''
}
