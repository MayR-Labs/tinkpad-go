// What a run gave: text, values, errors and queries
import { useState, useEffect, useLayoutEffect, useRef } from 'preact/hooks'
import { memo } from 'preact/compat'
import { createContext } from 'preact'
import { useContext } from 'preact/hooks'
import { html, cx, Icon, plural, took } from './lib.js'
import { S, draw, copy, clear } from './state.js'
import { goTo } from './editor.js'

// ---------- text with terminal colours ----------

const basic = ['#5c6370', '#d6405a', '#2c8a4b', '#a8700a', '#2f6fdf', '#a344b8', '#0f8596', '#8a919e']
const cube = (n) => (n < 16 ? basic[n % 8] : n > 231 ? `rgb(${Array(3).fill((n - 232) * 10 + 8)})` : `rgb(${[36, 6, 1].map((d) => [0, 95, 135, 175, 215, 255][Math.floor((n - 16) / d) % 6])})`)

function parts(text) {
  // A carriage return starts the line again, as progress bars do
  if (text.includes('\r')) text = text.replace(/\r\n/g, '\n').replace(/[^\n]*\r(?=[^\n])/g, '').replace(/\r/g, '')
  if (!text.includes('\x1b')) return text
  const out = []
  let st = {}, at = 0
  for (const m of text.matchAll(/\x1b(?:\[([\d;:]*)([A-Za-z])|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])/g)) {
    push(text.slice(at, m.index))
    at = m.index + m[0].length
    if (m[2] !== 'm') continue
    const n = (m[1] || '0').split(/[;:]/).map(Number)
    for (let i = 0; i < n.length; i++) {
      const c = n[i]
      if (c === 0) st = {}
      else if (c === 1) st = { ...st, b: true }
      else if (c === 2) st = { ...st, dim: true }
      else if (c === 3) st = { ...st, i: true }
      else if (c === 4) st = { ...st, u: true }
      else if (c === 22) st = { ...st, b: false, dim: false }
      else if (c === 23) st = { ...st, i: false }
      else if (c === 24) st = { ...st, u: false }
      else if ((c >= 30 && c <= 37) || (c >= 90 && c <= 97)) st = { ...st, fg: c === 90 ? 'dim' : 'a' + (c % 10) }
      else if (c === 39) st = { ...st, fg: null }
      else if (c === 38 || c === 48) {
        const color = n[i + 1] === 5 ? cube(n[i + 2]) : `rgb(${n.slice(i + 2, i + 5)})`
        i += n[i + 1] === 5 ? 2 : 4
        if (c === 38) st = { ...st, fg: color }
      }
    }
  }
  push(text.slice(at))
  return out
  function push(s) {
    if (!s) return
    if (!Object.values(st).some(Boolean)) return out.push(s)
    const named = st.fg && /^(a\d|dim)$/.test(st.fg)
    out.push(html`<span class=${cx(st.b && 'b1', (st.dim || st.fg === 'dim') && 'dim', st.i && 'it', st.u && 'un', named && st.fg)} style=${st.fg && !named ? { color: st.fg } : undefined}>${s}</span>`)
  }
}
const Text = memo(({ text, stream }) => html`<span class=${stream === 'stderr' ? 'bad' : undefined}>${parts(text)}</span>`)

// Line is a link to a line of the pad, or only its number when the output is
// of an earlier run, whose code isn't in the editor
const Past = createContext(false)
const Line = ({ n, col, tiny }) => (useContext(Past) ? html`<span class="faint small">line ${n}</span>` : html`<button type="button" class=${tiny ? 'tiny' : 'link'} onClick=${() => goTo(n, col)}>line ${n}</button>`)

// ---------- values ----------

const quote = (s) => JSON.stringify(s)
const leaf = (n) => (n.k === 'str' ? quote(n.v) : n.v ?? '')
const Leaf = ({ n }) => html`<span class=${'v v-' + n.k}>${n.c && html`<span class="v-c">${n.c} </span>`}${leaf(n)}${n.m && html`<span class="more">… cut here</span>`}</span>`
const has = (n) => Array.isArray(n.i)
const size = (n) => (n.k === 'list' ? plural(n.n, 'item') : plural(n.n, n.k === 'obj' ? 'property' : 'key', n.k === 'obj' ? 'properties' : 'keys'))

// brief is the start of a closed value, on one line
function brief(n, room = 70) {
  if (!has(n)) return leaf(n)
  const [a, b] = n.k === 'list' ? '[]' : '{}'
  let s = ''
  for (const [k, v] of n.i) {
    const one = (n.k === 'list' ? '' : k + ': ') + (has(v) ? (v.c ? v.c + ' ' : '') + (v.k === 'list' ? '[…]' : '{…}') : leaf(v))
    if (s.length + one.length > room) { s += s ? ', …' : one.slice(0, room) + '…'; break }
    s += (s ? ', ' : '') + one
  }
  return a + s + b
}

function Tree({ n, name, open: first, deep = 0 }) {
  const [on, setOn] = useState(first)
  const key = name !== undefined && html`<span class="key">${name}</span><span class="v-p">: </span>`
  if (!has(n)) return html`<div class="row">${key}<${Leaf} n=${n} /></div>`
  if (!n.i.length) return html`<div class="row">${key}${n.c && html`<span class="v-c">${n.c} </span>`}<span class="v-p">${n.m ? size(n) + ', too deep to show' : n.k === 'list' ? '[]' : '{}'}</span></div>`
  return html`<div class="branch">
    <button type="button" class=${cx('row', on && 'on')} aria-expanded=${on} onClick=${() => setOn(!on)}><${Icon} name="next" />${key}${n.c && html`<span class="v-c">${n.c} </span>`}<span class="v-p">${on ? size(n) : brief(n)}</span></button>
    ${on && html`<div class="kids">${n.i.map(([k, v], i) => html`<${Tree} key=${i} n=${v} name=${k} deep=${deep + 1} open=${deep < 1 && n.i.length <= 12 && has(v) && v.i.length <= 12} />`)}
      ${n.m && html`<div class="row faint">${n.n > n.i.length ? `… ${(n.n - n.i.length).toLocaleString()} more` : '… more'}</div>`}</div>`}
  </div>`
}

// asTable reads a list of records, or returns null
function asTable(n) {
  if (!has(n) || !n.i.length || !n.i.every(([, v]) => has(v) && v.k !== 'list' && v.i.length)) return null
  const names = [...new Set(n.i.flatMap(([, v]) => v.i.map(([k]) => String(k))))]
  if (names.length > 60) return null
  return { names, rows: n.i.map(([k, v]) => [k, new Map(v.i.map(([a, b]) => [String(a), b]))]) }
}
const Table = ({ t, n }) => html`<div class="tablebox"><table><thead><tr><th></th>${t.names.map((x) => html`<th key=${x}>${x}</th>`)}</tr></thead>
  <tbody>${t.rows.map(([k, r]) => html`<tr key=${k}><th>${k}</th>${t.names.map((x) => { const v = r.get(x); return html`<td key=${x} class=${v ? 'v-' + v.k : ''} title=${v && !has(v) ? v.v : undefined}>${v ? (has(v) ? brief(v, 40) : v.v) : ''}</td>` })}</tr>`)}</tbody></table></div>
  ${n.m && html`<p class="faint small">${t.rows.length} of ${n.n.toLocaleString()} are shown.</p>`}`

// plain writes a value for the clipboard, as JSON where it is JSON
function plain(n, pad = '') {
  if (!has(n)) return n.k === 'str' ? quote(n.v) : n.k === 'nil' ? 'null' : n.k === 'num' ? (/^-?\d+(\.\d+)?(e[+-]?\d+)?$/i.test(n.v) ? n.v : quote(n.v)) : n.k === 'bool' ? n.v.toLowerCase() : quote(n.v ?? '')
  const [a, b] = n.k === 'list' ? '[]' : '{}'
  if (!n.i.length) return a + b
  const deep = pad + '  '
  return a + '\n' + n.i.map(([k, v]) => deep + (n.k === 'list' ? '' : quote(String(k)) + ': ') + plain(v, deep)).join(',\n') + '\n' + pad + b
}

const Value = memo(({ data }) => {
  const n = data.value, t = asTable(n)
  const [table, setTable] = useState(!!t && t.rows.length > 1 && t.rows.every(([, r]) => [...r.values()].every((v) => !has(v))))
  const label = data.label === 'dump' || !data.label ? '' : data.label
  return html`<div class="value">
    <div class="tools">${data.line && html`<${Line} n=${data.line} tiny />`}${label && html`<span class="faint small">${label}</span>`}
      ${t && html`<button type="button" class="tiny" aria-pressed=${table} onClick=${() => setTable(!table)}>${table ? 'Tree' : 'Table'}</button>`}
      <button type="button" class="tiny" aria-label="Copy the value" title="Copy" onClick=${() => copy(!has(n) && n.k === 'str' ? n.v : plain(n), 'Copied the value')}><${Icon} name="copy" /></button></div>
    ${table && t ? html`<${Table} t=${t} n=${n} />` : n.k === 'str' && !n.c && n.v.includes('\n') ? html`<pre class="out v-str">${n.v}</pre>` : html`<${Tree} n=${n} open=${true} />`}
  </div>`
})

// ---------- errors ----------

const short = (file, root) => (root && file.startsWith(root) ? file.slice(root.length + 1) : file)
const Frame = ({ f, root }) => html`<li>${f.pad ? html`<${Line} n=${f.line} col=${f.col} />` : html`<span class="wrap">${short(f.file, root)}${f.line ? ':' + f.line : ''}</span>`}${f.fn && html` <span class="faint">${f.fn}</span>`}</li>`

const Wrong = memo(({ data, root }) => {
  const [all, setAll] = useState(false)
  const trace = data.trace || [], own = trace.find((f) => f.pad), first = trace[0]
  return html`<div class=${cx('wrong', data.mild && 'mild')} role=${data.mild ? undefined : 'alert'}>
    <div><strong>${data.type}</strong>${own && html`<${Line} n=${own.line} col=${own.col} />`}</div>
    ${data.message && html`<pre>${data.message}</pre>`}
    ${data.value && html`<${Tree} n=${data.value} open=${true} />`}
    ${data.cause && html`<p class="small">Caused by ${data.cause}</p>`}
    ${first && !first.pad && html`<p class="small wrap">In ${short(first.file, root)}${first.line ? ':' + first.line : ''}</p>`}
    ${trace.length > 1 && html`<button type="button" class="tiny" aria-expanded=${all} onClick=${() => setAll(!all)}>${all ? 'Hide the trace' : `Show the trace (${trace.length})`}</button>${all && html`<ol>${trace.map((f, i) => html`<${Frame} key=${i} f=${f} root=${root} />`)}</ol>`}`}
  </div>`
})

// ---------- queries ----------

function Queries({ list }) {
  const times = {}
  for (const { data: q } of list) times[q.sql] = (times[q.sql] || 0) + 1
  const often = Object.entries(times).filter(([, n]) => n > 2).sort((a, b) => b[1] - a[1])[0]
  const ms = list.reduce((s, { data: q }) => s + (q.ms || 0), 0)
  return html`<div class="queries"><p class="small muted">${plural(list.length, 'query', 'queries')}, ${ms.toFixed(1)} ms</p>
    ${often && html`<div class="note warn"><${Icon} name="alert" /><span>One query ran ${often[1]} times. Loading those records together may need only one.</span></div>`}
    ${list.map(({ data: q }, i) => html`<div class="query" key=${i}><pre>${q.sql}</pre><div>${q.with?.length > 0 && html`<span class="mono wrap">${q.with.join(', ')}</span>`}<span class="sp"></span><span class="faint">${q.ms} ms</span><button type="button" class="tiny" aria-label="Copy the query" title="Copy" onClick=${() => copy(q.sql)}><${Icon} name="copy" /></button></div></div>`)}</div>`
}

// ---------- the pane ----------

const ends = { done: ['ok', 'Done'], failed: ['bad', 'Failed'], stopped: ['warn', 'Stopped'], timeout: ['warn', 'Out of time'], output: ['warn', 'Stopped'] }

function Clock({ since }) {
  const [, again] = useState(0)
  useEffect(() => { const t = setInterval(() => again((n) => n + 1), 100); return () => clearInterval(t) }, [])
  const s = Math.max(0, Date.now() - new Date(since)) / 1000
  return s < 0.3 ? 'Running' : `Running, ${s.toFixed(1)} s`
}

// A flood of text freezes the page, so only its end is drawn at first
const early = (list) => {
  let i = list.length, room = 3e5
  while (i > 0 && list.length - i < 300 && room > 0) room -= list[--i].text?.length || 500
  return i
}

// visible leaves out what isn't shown in the order it came
function visible(events) {
  const shown = events.filter((e) => e.t !== 'query' && e.t !== 'end'), last = shown[shown.length - 1]
  // null after something was printed says nothing: most calls give it back
  return last?.t === 'value' && last.data.value.k === 'nil' && !last.data.label && shown.length > 1 ? shown.slice(0, -1) : shown
}
const textOf = (shown) => shown.map((e) => (e.t === 'out' ? e.text.replace(/\x1b\[[\d;]*[A-Za-z]/g, '') : e.t === 'value' ? plain(e.data.value) + '\n' : `${e.data.type}: ${e.data.message}\n`)).join('')

function Blocks({ shown, left = 0, id, root }) {
  // Text that follows text belongs together: a piece can end inside a line
  const blocks = []
  shown.slice(left).forEach((e, i) => { const b = blocks[blocks.length - 1]; e.t === 'out' && b?.out ? b.out.push(e) : blocks.push(e.t === 'out' ? { out: [e], key: left + i } : { e, key: id + ':' + (left + i) }) })
  return blocks.map(({ out, e, key }) => out ? html`<pre class="out" key=${key}>${out.map((o, i) => html`<${Text} key=${i} text=${o.text} stream=${o.stream} />`)}</pre>` : e.t === 'value' ? html`<${Value} key=${key} data=${e.data} />` : e.t === 'error' ? html`<${Wrong} key=${key} data=${e.data} root=${root} />` : null)
}

// Earlier is what a run in the history gave
export function Earlier({ id, kept, root }) {
  const shown = visible(kept.events), queries = kept.events.filter((e) => e.t === 'query'), end = kept.events.find((e) => e.t === 'end')
  return html`<${Past.Provider} value=${true}><div class="earlier">
    <${Blocks} shown=${shown} id=${id} root=${root} />
    ${!shown.length && html`<p class="muted small">${end?.reason === 'failed' ? `It ended with exit code ${end.code}.` : 'It printed nothing.'}</p>`}
    ${kept.cut && html`<p class="faint small">Only the beginning was kept.</p>`}
    ${queries.length > 0 && html`<${Queries} list=${queries} />`}
    ${shown.length > 0 && html`<div><button type="button" class="tiny" onClick=${() => copy(textOf(shown), 'Copied the output')}>Copy the output</button></div>`}
  </div><//>`
}

export function Output({ pad, root }) {
  const r = S.runs[pad.id], box = useRef(null), low = useRef(true)
  const [all, setAll] = useState(0)
  const n = r?.events.length
  // Follow what is printed, but show a long value or error from its start
  const drawn = useRef(''), put = useRef(-1)
  useLayoutEffect(() => {
    const el = box.current, now = pad.id + r?.id, fresh = drawn.current !== now
    if (fresh) { drawn.current = now; low.current = !!r?.running }
    if (!el || (!low.current && !fresh)) return
    const end = el.scrollHeight - el.clientHeight, last = el.querySelector(':scope > :is(.value, .wrong):last-child')
    el.scrollTop = !low.current ? 0 : last ? Math.min(end, last.offsetTop - el.offsetTop - 14) : end
    put.current = el.scrollTop
    if (!r.running) low.current = false
  })
  if (!r) return html`<section class="pane output" aria-label="Output"><div class="bar"><h2>Output</h2></div><div class="blank"><p class="muted">Press <kbd>${navigator.platform.startsWith('Mac') ? '⌘ Return' : 'Ctrl+Enter'}</kbd> to run.<br />The last line’s value shows here, so you don’t have to print it.</p></div></section>`
  const end = r.events.find((e) => e.t === 'end'), queries = r.events.filter((e) => e.t === 'query')
  const shown = visible(r.events)
  const left = all === r.id ? 0 : early(shown)
  const [kind, word] = ends[end?.reason] || []
  const onQueries = r.tab === 'sql' && queries.length > 0
  return html`<section class="pane output" aria-label="Output">
    <div class="bar">
      ${queries.length ? html`<div class="seg" role="group" aria-label="Show"><button type="button" class=${cx(!onQueries && 'on')} aria-pressed=${!onQueries} onClick=${() => { r.tab = 'out'; draw() }}>Output</button><button type="button" class=${cx(onQueries && 'on')} aria-pressed=${onQueries} onClick=${() => { r.tab = 'sql'; draw() }}>Queries ${queries.length}</button></div>` : html`<h2>Output</h2>`}
      <span role="status" class=${cx('pill', r.running ? 'ac' : kind)}>${r.running ? html`<i class="spin"></i><${Clock} since=${r.began} />` : html`${word}${end?.ms ? ` in ${took(end.ms)}` : ''}`}</span>
      <span class="sp"></span>
      <button type="button" class="b s q only" aria-label="Copy the output" title="Copy the output" disabled=${!shown.length} onClick=${() => copy(textOf(shown), 'Copied the output')}><${Icon} name="copy" /></button>
      <button type="button" class="b s q only" aria-label="Clear the output" title="Clear" disabled=${r.running} onClick=${() => clear(pad.id)}><${Icon} name="trash" /></button>
    </div>
    <div class="flow" ref=${box} tabindex="0" onScroll=${(e) => { const el = e.currentTarget; if (r.running && Math.abs(el.scrollTop - put.current) > 1) low.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40 }}>
      ${onQueries ? html`<${Queries} list=${queries} />` : html`
        ${left > 0 && html`<p class="small"><button type="button" class="link" onClick=${() => setAll(r.id)}>Show what came before</button></p>`}
        <${Blocks} shown=${shown} left=${left} id=${r.id} root=${root} />
        ${end && !shown.length && end.reason === 'done' && html`<p class="muted">It ran, and printed nothing.</p>`}
        ${end?.reason === 'failed' && !shown.some((e) => e.t === 'error' && !e.data.mild) && html`<div class="note bad"><${Icon} name="alert" /><span>It ended with exit code ${end.code}.</span></div>`}
        ${end?.reason === 'timeout' && html`<div class="note warn"><${Icon} name="alert" /><span>It ran for ${took(S.settings.timeout * 1000)} and was stopped. You can change the limit in Settings.</span></div>`}
        ${end?.reason === 'output' && html`<div class="note warn"><${Icon} name="alert" /><span>It printed more than 5 MB and was stopped.</span></div>`}`}
    </div>
  </section>`
}
