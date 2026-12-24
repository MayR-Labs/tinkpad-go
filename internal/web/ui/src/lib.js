// Shared helpers: the htm binding, icons and small utilities
import { h } from 'preact'
import htm from 'htm'

export const html = htm.bind(h)
export const cx = (...names) => names.filter(Boolean).join(' ')
export const plural = (n, one, many = one + 's') => `${n.toLocaleString()} ${n === 1 ? one : many}`
export const isMac = /Mac|iPhone|iPad/.test(navigator.platform)
export const mod = isMac ? '⌘' : 'Ctrl+'
export const alt = isMac ? '⌥' : 'Alt+'

export const took = (ms) => (ms < 1000 ? `${ms} ms` : ms < 60000 ? `${(ms / 1000).toFixed(ms < 10000 ? 2 : 1)} s` : `${Math.floor(ms / 60000)} min ${Math.round((ms % 60000) / 1000)} s`)
export const clock = (at) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
export function day(at) {
  const d = new Date(at), days = Math.round((new Date(new Date().toDateString()) - new Date(d.toDateString())) / 864e5)
  return days === 0 ? 'Today' : days === 1 ? 'Yesterday' : d.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' })
}

export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const t = document.createElement('textarea')
    t.value = text
    t.className = 'offscreen'
    document.body.append(t)
    t.select()
    const ok = document.execCommand('copy')
    t.remove()
    return ok
  }
}

const P = {
  mark: 'M6 4h12v16l-6-4-6 4z', marks: 'M8 7h11v14l-5.5-3.5L8 21zM5 17V3h11',
  play: 'M7 5l11 7-11 7z', stop: 'M7 7h10v10H7z', plus: 'M12 5v14M5 12h14', x: 'M6 6l12 12M18 6L6 18', caret: 'M7 10l5 5 5-5', next: 'M10 6l6 6-6 6',
  hist: 'M4 12a8 8 0 1 0 3-6.2L4 8M4 4v4h4M12 8v4l3 2', gear: 'M4 7h9M17 7h3M15 5v4M4 17h3M11 17h9M9 15v4', copy: 'M9 9h11v11H9zM5 15H4V4h11v1',
  trash: 'M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3', folder: 'M3 6h6l2 2h10v11H3z', alert: 'M12 4l9 16H3zM12 10v4M12 17h.01', info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v5M12 8h.01',
  check: 'M5 12l5 5 9-10', pen: 'M4 20l1-4L16 5l3 3L8 19zM14 7l3 3', undo: 'M8 5L4 9l4 4M4 9h10a5 5 0 0 1 0 10h-3', open: 'M9 4H4v16h16v-5M13 4h7v7M20 4l-9 9', power: 'M12 3v9M7 6a8 8 0 1 0 10 0',
  search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM16 16l4 4', refresh: 'M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7', down: 'M12 4v11M7 11l5 5 5-5M5 20h14', clear: 'M5 19h14M8 15l8-8 3 3-7 7H9z',
}
export const Icon = ({ name }) => html`<svg class=${'i i-' + name} viewBox="0 0 24 24" aria-hidden="true"><path d=${P[name]} /></svg>`

// Mark is the logo, in the accent colour: a notepad with a prompt and a cursor,
// which make a T with the bound edge of the pad
export const Mark = () => html`<svg class="mark" viewBox="0 0 32 32" aria-hidden="true"><path class="edge" d="M0 0H32V9.8H26A2.4 2.4 0 0 0 23.6 12.2V24.8A1.6 1.6 0 0 1 22 26.4H18.8A1.6 1.6 0 0 1 17.2 24.8V12.2A2.4 2.4 0 0 0 14.8 9.8H0z" /><path class="holes" d="M8 4.9h0M16 4.9h0M24 4.9h0" /><path class="prompt" d="M6.6 15.3L11.6 20.2 6.6 25.1" /></svg>`

// Badge is the logo of a language or framework (public/logos)
const logos = ['javascript', 'node', 'php', 'laravel', 'python', 'django', 'dart', 'go']
export const Badge = ({ kind, big }) => (logos.includes(kind)
  ? html`<img class=${cx('badge', big && 'big')} src=${`logos/${kind}.svg`} alt="" draggable=${false} />`
  : html`<span class=${cx('badge none', kind === 'regex' && 're', big && 'big')} aria-hidden="true">${kind === 'regex' ? '.*' : '?'}</span>`)

// hints show in an empty pad
export const hints = {
  javascript: "const res = await fetch('https://api.github.com/zen')\nawait res.text()",
  node: "import { readFile } from 'node:fs/promises'\nJSON.parse(await readFile('package.json')).name",
  php: "array_map(fn ($n) => $n ** 2, range(1, 5))",
  laravel: 'User::latest()->take(5)->get()',
  python: 'from datetime import date\n(date(2027, 1, 1) - date.today()).days',
  django: 'User.objects.order_by("-date_joined")[:5]',
  go: 'words := strings.Fields("tink pad")\nstrings.Join(words, "")',
  dart: "final words = ['tink', 'pad'];\nwords.map((w) => w.toUpperCase()).join()",
}
