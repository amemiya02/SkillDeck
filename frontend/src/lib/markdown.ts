import { Marked } from 'marked'
import Prism from 'prismjs'
import 'prismjs/components/prism-bash'
import 'prismjs/components/prism-css'
import 'prismjs/components/prism-diff'
import 'prismjs/components/prism-go'
import 'prismjs/components/prism-javascript'
import 'prismjs/components/prism-json'
import 'prismjs/components/prism-markdown'
import 'prismjs/components/prism-python'
import 'prismjs/components/prism-rust'
import 'prismjs/components/prism-sql'
import 'prismjs/components/prism-toml'
import 'prismjs/components/prism-typescript'
import 'prismjs/components/prism-yaml'

function escapeHTML(raw: string): string {
  return raw
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
}

const langAlias: Record<string, string> = {
  sh: 'bash',
  shell: 'bash',
  zsh: 'bash',
  ts: 'typescript',
  tsx: 'typescript',
  js: 'javascript',
  jsx: 'javascript',
  py: 'python',
  yml: 'yaml',
  md: 'markdown',
  golang: 'go',
}

export function highlightCode(code: string, lang?: string): string {
  const normalized = (lang ?? '').trim().toLowerCase()
  const mapped = langAlias[normalized] ?? normalized
  const grammar = mapped ? Prism.languages[mapped] : undefined
  if (!grammar) {
    return escapeHTML(code)
  }
  return Prism.highlight(code, grammar, mapped)
}

export function inferLanguageFromPath(relPath: string): string {
  const lower = relPath.toLowerCase()
  const ext = lower.includes('.') ? lower.slice(lower.lastIndexOf('.') + 1) : ''
  return langAlias[ext] ?? ext
}

const marked = new Marked({
  gfm: true,
  breaks: false,
  renderer: {
    code({ text, lang }) {
      const highlighted = highlightCode(text, lang)
      const langClass = lang ? `language-${escapeHTML(lang)}` : ''
      return `<pre class="${langClass}"><code>${highlighted}</code></pre>`
    },
    html({ text }) {
      // Render raw HTML inside untrusted SKILL.md files safely as escaped text.
      return escapeHTML(text)
    },
  },
})

export function renderMarkdown(md: string): string {
  if (!md.trim()) return ''
  return marked.parse(md, { async: false }) as string
}
