// Everything the UI knows, in one object. Changing it and calling draw()
// updates the page. The daemon is the source of truth; follow() keeps up.
import { api, post, put, del, follow, signIn, hasToken } from './api.js'
import { copyText } from './lib.js'

// native asks the Mac app this page is shown in. It is not there in a browser.
const host = window.webkit?.messageHandlers?.tinkpad
export const native = host && ((what) => host.postMessage(what))

export const S = {
  ready: false,
  version: '',
  home: '',
  kinds: [],
  pads: [], // { id, kind, project, title }
  closed: [],
  projects: [],
  settings: {},
  runs: {}, // pad -> { id, running, began, events, tab }
  programs: {}, // pad -> what runs it, or { loading }
  at: null, // the pad on show
  over: null, // the open dialog or drawer, { kind, ... }
  menu: null,
  toast: null,
  offline: false,
  locked: null, // why this page has no key
  starting: false, // the Mac app is starting Tinkpad
}

let tick = () => {}, waiting = false
export const onDraw = (f) => { tick = f }
// Output can come faster than the screen draws. A covered window may get no
// frames, so a timer stands by.
export const draw = () => {
  if (waiting) return
  waiting = true
  const go = () => { if (!waiting) return; waiting = false; cancelAnimationFrame(frame); clearTimeout(late); tick() }
  const frame = requestAnimationFrame(go), late = setTimeout(go, 120)
}

const me = Math.random().toString(36).slice(2)

// ---------- messages to the person ----------

let timer
export function say(text, more = {}) {
  S.toast = { text, ...more }
  clearTimeout(timer)
  timer = setTimeout(() => { S.toast = null; draw() }, more.undo ? 9000 : more.bad ? 8000 : 2800)
  draw()
}
export function fail(e) {
  if (e?.status === 401) {
    if (native && S.ready && !S.locked) revive() // Tinkpad was started again, as after an update
    S.locked = e.message
    return draw()
  }
  if (e?.code === 'offline') { S.offline = true; return draw() }
  if (!e?.status) console.error(e)
  const s = e?.message || String(e)
  say(s[0].toUpperCase() + s.slice(1), { bad: true })
}
export const act = (f) => (...a) => Promise.resolve().then(() => f(...a)).catch(fail)
export const open = (kind, more = {}) => { S.over = { kind, ...more }; S.menu = null; draw() }
export const shut = () => { S.over = null; draw() }
export const copy = async (text, what = 'Copied') => say((await copyText(text)) ? what : 'Your browser blocked copying')
export const menu = (e, items) => {
  e.preventDefault()
  const r = e.currentTarget.getBoundingClientRect()
  S.menu = { ...(e.type === 'contextmenu' ? { x: e.clientX, y: e.clientY } : { x: r.left, y: r.bottom + 5 }), items: items.filter(Boolean), from: e.currentTarget }
  draw()
}

// ---------- looking things up ----------

export const padOf = (id = S.at) => S.pads.find((p) => p.id === id)
export const projectOf = (pad) => S.projects.find((p) => p.id === pad?.project)
export const tilde = (path) => (S.home && (path + '/').replaceAll('\\', '/').startsWith(S.home.replaceAll('\\', '/') + '/') ? '~' + path.slice(S.home.length) : path)
export const kindOf = (id) => S.kinds.find((k) => k.id === id)
export function nameOf(pad) {
  if (!pad) return ''
  if (pad.title) return pad.title
  if (!pad.kind) return 'New pad'
  const project = projectOf(pad), same = S.pads.filter((p) => !p.title && p.kind === pad.kind && p.project === pad.project)
  const base = project ? project.name : kindOf(pad.kind)?.name || pad.kind
  return same.length > 1 && same[0] !== pad ? `${base} ${same.indexOf(pad) + 1}` : base
}

// ---------- code ----------

// The editor tells what is typed; it is saved soon after, and before a run
export const code = {} // pad -> text
const unsaved = new Map() // pad -> timer
let onReplace = () => {}
export const onCode = (f) => { onReplace = f }

export function typed(id, text) {
  code[id] = text
  clearTimeout(unsaved.get(id))
  unsaved.set(id, setTimeout(act(() => flush(id)), 300))
}
async function flush(id, more) {
  if (!unsaved.has(id)) return
  clearTimeout(unsaved.get(id))
  unsaved.delete(id)
  try {
    await put(`/pads/${id}`, { code: code[id], page: me }, more)
  } catch (e) {
    if (e.status === 404) return // closed in another window
    if (!unsaved.has(id)) unsaved.set(id, 0) // tried again when Tinkpad is back
    throw e
  }
}
const flushAll = (more) => Promise.all([...unsaved.keys()].map((id) => flush(id, more).catch(() => {})))
addEventListener('pagehide', () => flushAll({ keepalive: true }))
addEventListener('visibilitychange', () => { if (document.hidden) flushAll({ keepalive: true }) })

function takeCode(id, text) {
  if (unsaved.has(id) || code[id] === text) return
  code[id] = text
  onReplace(id, text)
}

// ---------- pads ----------

export function show(id) {
  if (!padOf(id)) return
  S.at = id
  sessionStorage.setItem('tinkpad-pad', id)
  S.menu = null
  findProgram(id)
  draw()
}

let next = null // a pad to show once it is in the list
const showSoon = (id) => { padOf(id) ? show(id) : (next = id) }

export const newPad = act(async (kind = '', project = '', text = '', more = {}) => showSoon((await post('/pads', { kind, project, code: text, ...more })).id))

export const closePad = act(async (id) => {
  await flush(id).catch(() => {})
  const i = S.pads.findIndex((p) => p.id === id), had = (code[id] || '').trim(), name = nameOf(padOf(id))
  if (S.at === id) { const to = S.pads[i + 1] || S.pads[i - 1]; to ? show(to.id) : (S.at = null) }
  await del(`/pads/${id}`)
  if (had) say(`Closed ${name}`, { undo: reopen })
})
export const reopen = act(async (id = '') => {
  if (typeof id !== 'string') id = ''
  S.toast = null
  showSoon((await post('/reopen', { id })).id)
})
export const rename = act((id, title) => put(`/pads/${id}`, { title }))
export const setKind = act(async (id, kind, project = '') => {
  await flush(id)
  await put(`/pads/${id}`, { kind, project })
})
export const move = act((id, before) => {
  const ids = S.pads.map((p) => p.id).filter((x) => x !== id)
  ids.splice(before === null ? ids.length : ids.indexOf(before), 0, id)
  S.pads.sort((a, b) => ids.indexOf(a.id) - ids.indexOf(b.id))
  draw()
  return put('/order', ids)
})

// ---------- running ----------

export const findProgram = act(async (id, again) => {
  const pad = padOf(id)
  if (!kindOf(pad?.kind)?.lang || (S.programs[id] && !again)) return
  S.programs[id] = { ...S.programs[id], loading: true }
  draw()
  try { S.programs[id] = await api(`/pads/${id}/program`) } catch (e) {
    if (e.status !== 422) { delete S.programs[id]; throw e }
    S.programs[id] = { problem: e.message, hints: [] }
  }
  draw()
})

// choose picks the version a pad runs with: for the pad, its project or, with 'settings', every pad
export const choose = act((id, where, path) => put(`/pads/${id}/program`, { for: where, path }))

// Why a project isn't one to try things in, once the person agreed to go on.
// It is forgotten when the page is loaded again, and doesn't cover another reason.
const agreed = {}
export const run = act(async (id = S.at) => {
  const pad = padOf(id)
  if (!kindOf(pad?.kind)?.lang || S.runs[id]?.running) return
  const project = projectOf(pad)
  try {
    await flush(id)
    await post(`/pads/${id}/run`, { code: code[id] || '', agreed: agreed[project?.id] || '' })
  } catch (e) {
    if (e.code === 'live') {
      return open('confirm', { title: `Run this in ${project.name}?`, text: `${e.message}. Your code runs for real there, and what it changes stays changed. You won’t be asked again until you reload this page.`, yes: 'Run it', danger: true, run: () => { agreed[project.id] = e.message; run(id) } })
    }
    findProgram(id, true) // it may have been uninstalled
    throw e
  }
})
export const stop = act((id = S.at) => (S.runs[id]?.running ? post(`/pads/${id}/stop`) : null))
export const clear = act((id = S.at) => (S.runs[id] ? post(`/pads/${id}/clear`) : null))

function happened(m) {
  const r = S.runs[m.pad]
  if (!r || r.id !== m.run) return
  const e = m.event, last = r.events[r.events.length - 1]
  // Pieces of a fair size, so a long output draws only its last one again
  if (e.t === 'out' && last?.t === 'out' && last.stream === e.stream && last.text.length < 32768) r.events[r.events.length - 1] = { ...last, text: last.text + e.text }
  else r.events.push(e)
  if (e.t === 'end') r.running = false
}

// ---------- settings ----------

export const set = act(async (change) => {
  Object.assign(S.settings, change)
  look()
  draw()
  await put('/settings', change)
})
export function look() {
  const r = document.documentElement, s = S.settings
  if (s.theme === 'light' || s.theme === 'dark') r.dataset.theme = s.theme
  else delete r.dataset.theme
  r.dataset.accent = s.accent || 'violet'
  r.style.setProperty('--code', (s.font || 14) + 'px')
}

// ---------- following the daemon ----------

// What decides a pad's program. When it changes, the program is looked up again.
const asked = {}
function programs() {
  for (const p of S.pads) {
    const now = JSON.stringify([p.kind, p.project, p.program, projectOf(p)?.programs, S.settings.programs])
    if (asked[p.id] !== now) { asked[p.id] = now; delete S.programs[p.id] }
  }
  findProgram(S.at)
}

function lists(m) {
  Object.assign(S, { pads: m.pads, closed: m.closed, projects: m.projects })
  for (const p of m.pads) if (!(p.id in code) || m.t === 'state') takeCode(p.id, m.codes[p.id] ?? '')
  for (const id of Object.keys(code)) if (!padOf(id)) { delete code[id]; delete S.runs[id]; delete S.programs[id]; clearTimeout(unsaved.get(id)); unsaved.delete(id) }
  if (next && padOf(next)) { const id = next; next = null; show(id) }
  if (!padOf(S.at)) {
    const before = padOf(sessionStorage.getItem('tinkpad-pad')) || S.pads[0]
    S.at = null
    if (before) show(before.id)
  }
  programs()
}

let calling
function call(name) { // a tab in the background can only wave from its title
  clearInterval(calling)
  if (document.hasFocus()) return
  let on = false
  calling = setInterval(() => { on = !on; document.title = on ? `● ${name}` : title() }, 900)
}
addEventListener('focus', () => { clearInterval(calling); document.title = title() })
export const title = () => (padOf() ? `${nameOf(padOf())} · Tinkpad` : 'Tinkpad')

function on(m) {
  switch (m.t) {
    case 'state':
      Object.assign(S, { ready: true, offline: false, locked: null, version: m.version, home: m.home, kinds: m.kinds, settings: m.settings, runs: m.runs, programs: {} })
      look()
      lists(m)
      flushAll()
      break
    case 'lists': lists(m); break
    case 'code': if (m.page !== me) takeCode(m.pad, m.code); break
    case 'focus': findProgram(m.pad, true); S.over = null; show(m.pad); call(nameOf(padOf(m.pad))); break
    case 'began': S.runs[m.pad] = { id: m.run, running: true, began: m.at, events: [], tab: 'out' }; break
    case 'event': happened(m); break
    case 'cleared': delete S.runs[m.pad]; break
    case 'settings': S.settings = m.settings; look(); programs(); break
    default: return
  }
  draw()
}

export async function start() {
  try { next = await signIn() } catch (e) { return fail(e) }
  if (!hasToken()) { S.locked = 'This page has no key to Tinkpad'; return draw() }
  keepUp()
}

// revive has the Mac app start Tinkpad if it stopped, and goes on with it in
// this page, so what was typed meanwhile is still there and gets saved
export const revive = async () => {
  if (S.starting) return
  S.starting = true
  draw()
  try {
    const link = new URL(await native('start'))
    if (link.origin !== location.origin) return void location.replace(link) // it is on another port now
    next = (await signIn(link.hash)) || next
    keepUp()
  } catch (e) { fail(e.message ? e : new Error(String(e))) }
  S.starting = false
  draw()
}

let following = false, hurry = () => {}
async function keepUp() {
  if (following) return hurry()
  following = true
  try { await keepFollowing() } finally { following = false }
}
async function keepFollowing() {
  for (let wait = 250; ; wait = Math.min(wait * 2, 5000)) {
    try {
      await follow((m) => { wait = 250; on(m) })
    } catch (e) {
      if (e.status) return fail(e)
    }
    S.offline = true
    draw()
    await new Promise((ok) => { hurry = ok; setTimeout(ok, wait) })
  }
}

// What the menus of the Mac app do, and its last question before it closes
const menus = { new: () => newPad(), close: () => S.at && closePad(S.at), reopen: () => reopen(), leave }
async function leave() {
  await flushAll()
  if (unsaved.size) { // Tinkpad is stopped, so it has to start once more to save this
    native('wait')
    await revive()
    await flushAll()
  }
  native('left')
}
if (native) addEventListener('tinkpad', (e) => (e.detail === 'leave' || (S.ready && !S.locked)) && menus[e.detail]?.())
