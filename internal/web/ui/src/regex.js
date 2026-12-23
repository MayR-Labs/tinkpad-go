// The regex playground: a pattern, a text, and what matches. JavaScript's own
// runs in a worker of this page, the others in the daemon.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import { EditorState, StateEffect, StateField } from '@codemirror/state'
import { Decoration, EditorView, keymap, lineNumbers, drawSelection, placeholder } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { html, cx, Icon, Badge, plural } from './lib.js'
import { api } from './api.js'
import { S, code, typed, draw, copy, newPad, open, fail } from './state.js'
import { Split } from './split.js'
import { inCode } from './regex-code.js'

// ---------- what a pad holds ----------

const flavours = [['javascript', 'JavaScript'], ['php', 'PHP'], ['python', 'Python'], ['go', 'Go']]
const flags = {
  javascript: { g: 'Find all, not only the first', i: 'Upper and lower case are the same', m: '^ and $ match at every line', s: '. matches line breaks too', u: 'Unicode: \\p{…} and whole characters', v: 'Unicode sets: [\\w--\\d]', y: 'Only where the last match ended' },
  php: { i: 'Upper and lower case are the same', m: '^ and $ match at every line', s: '. matches line breaks too', x: 'Spaces and # comments are left out', u: 'Unicode: text is UTF-8', U: 'Short matches first, unless with ?', D: '$ only matches at the very end', A: 'Only at the start', J: 'Two groups may have the same name' },
  python: { i: 'Upper and lower case are the same', m: '^ and $ match at every line', s: '. matches line breaks too', x: 'Spaces and # comments are left out', a: '\\w, \\d and \\s only match ASCII' },
  go: { i: 'Upper and lower case are the same', m: '^ and $ match at every line', s: '. matches line breaks too', U: 'Short matches first, unless with ?' },
}
const fresh = { flavour: 'javascript', pattern: '', flags: 'g', text: '', replace: null }

function parse(text) {
  try {
    const v = JSON.parse(text)
    const s = { ...fresh, ...(v && typeof v === 'object' && !Array.isArray(v) ? v : {}) }
    for (const k of ['pattern', 'flags', 'text']) s[k] = String(s[k] ?? '')
    if (!flags[s.flavour]) s.flavour = 'javascript'
    s.flags = [...new Set(s.flags)].filter((f) => f in flags[s.flavour]).join('')
    s.replace = typeof s.replace === 'string' ? s.replace : null
    return s
  } catch {
    return { ...fresh }
  }
}
export const patternOf = (text) => { const s = parse(text); return s.pattern || s.text.slice(0, 200) }

// ---------- trying ----------

// A new attempt stops the one before it: a slow pattern shouldn't hold up the
// next, or keep the computer busy for nothing.
const LIMIT = 2000
let worker, stop = () => {}
function inPage(q) {
  return new Promise((ok, no) => {
    const w = (worker ||= new Worker(new URL('./regex-worker.js', import.meta.url), { type: 'module' }))
    const end = (give, v, kill) => {
      clearTimeout(late)
      w.onmessage = w.onerror = null
      stop = () => {}
      if (kill) { w.terminate(); worker = null }
      give(v)
    }
    const late = setTimeout(() => end(no, new Error(`It took longer than ${LIMIT / 1000} seconds and was stopped`), true), LIMIT)
    stop = () => end(no, new Error('Stopped'), true)
    w.onmessage = ({ data }) => end(ok, data)
    w.onerror = () => end(no, new Error('The page couldn’t try the pattern'), true)
    w.postMessage(q)
  })
}
function outside(q) {
  const c = new AbortController()
  stop = () => c.abort()
  return api('/regex', { method: 'POST', body: q, signal: c.signal })
}
const attempt = (q) => { stop(); return q.flavour === 'javascript' ? inPage(q) : outside(q) }

// ---------- the text, with its matches marked ----------

const setHits = StateEffect.define()
const hits = StateField.define({
  create: () => Decoration.none,
  update(v, tr) {
    v = v.map(tr.changes)
    for (const e of tr.effects) if (e.is(setHits)) {
      const end = tr.state.doc.length
      v = Decoration.set(e.value.filter((g) => g.to > g.from && g.to <= end).map((g, i) => Decoration.mark({ class: i % 2 ? 'hit odd' : 'hit' }).range(g.from, g.to)))
    }
    return v
  },
  provide: (f) => EditorView.decorations.from(f),
})

function Subject({ pad, text, matches, onText, view }) {
  const box = useRef(null), said = useRef(onText)
  said.current = onText
  useLayoutEffect(() => {
    view.current = new EditorView({
      parent: box.current,
      state: EditorState.create({ doc: text, extensions: [
        EditorView.cspNonce.of(document.querySelector('meta[name=csp-nonce]').content), lineNumbers(), history(), drawSelection(), EditorView.lineWrapping, hits,
        placeholder('Text to try it on'), EditorView.contentAttributes.of({ 'aria-label': 'Text' }), keymap.of([...historyKeymap, ...defaultKeymap]),
        EditorView.updateListener.of((u) => u.docChanged && !u.transactions.some((t) => t.isUserEvent('tinkpad')) && said.current(u.state.doc.toString())),
      ] }),
    })
    return () => { view.current.destroy(); view.current = null }
  }, [pad.id])
  useLayoutEffect(() => { // changed in another window
    const v = view.current
    if (v.state.doc.toString() !== text) v.dispatch({ changes: { from: 0, to: v.state.doc.length, insert: text }, userEvent: 'tinkpad' })
  }, [text])
  useLayoutEffect(() => { view.current.dispatch({ effects: setHits.of(matches.map((m) => m[0])) }) }, [matches])
  return html`<section class="pane code" aria-label="Text" ref=${box}></section>`
}

// ---------- the pad ----------

const sheet = [['.', 'any character'], ['\\d \\w \\s', 'a digit, a letter or digit, a space'], ['[abc] [^abc]', 'one of these, none of these'], ['a|b', 'a or b'], ['a? a* a+', 'none or one, any number, one or more'], ['a{2,4}', 'two to four'], ['a+?', 'as few as possible'], ['^ $', 'the start, the end'], ['\\b', 'the edge of a word'], ['(a)', 'a group'], ['(?:a)', 'a group that isn’t kept']]
const own = {
  javascript: [['(?<name>a)', 'a group with a name'], ['(?=a) (?!a)', 'followed by a, or not'], ['(?<=a) (?<!a)', 'after a, or not'], ['$1 $<name>', 'a group, in the replacement']],
  php: [['(?<name>a)', 'a group with a name'], ['(?=a) (?!a)', 'followed by a, or not'], ['(?<=a) (?<!a)', 'after a, or not'], ['(?>a) a++', 'without going back'], ['$1 \\1', 'a group, in the replacement']],
  python: [['(?P<name>a)', 'a group with a name'], ['(?=a) (?!a)', 'followed by a, or not'], ['(?<=a) (?<!a)', 'after a, or not'], ['\\1 \\g<name>', 'a group, in the replacement']],
  go: [['(?P<name>a)', 'a group with a name'], ['${1} ${name}', 'a group, in the replacement'], ['(?=a) \\1', 'aren’t in Go, so no pattern can take forever']],
}

export function Regex({ pad }) {
  const st = parse(code[pad.id] || ''), view = useRef(null)
  const [got, setGot] = useState({ matches: [] }), [busy, setBusy] = useState(false)
  const replacing = useRef(false), first = (el) => { if (el && replacing.current) { replacing.current = false; el.focus() } }
  const change = (c) => { typed(pad.id, JSON.stringify({ ...parse(code[pad.id] || ''), ...c }, null, 2)); draw() }
  const key = JSON.stringify(st)
  useEffect(() => {
    if (!st.pattern) { setGot({ matches: [] }); setBusy(false); return }
    let gone = false
    const wait = setTimeout(async () => {
      setBusy(true)
      let r
      try { r = await attempt(st) } catch (e) {
        if (!gone && (e.status === 401 || e.code === 'offline')) fail(e)
        r = { matches: [], problem: e.message }
      }
      if (gone) return
      setGot({ ...r, of: st })
      setBusy(false)
    }, st.flavour === 'javascript' ? 60 : 250)
    return () => { gone = true; clearTimeout(wait); stop() }
  }, [key])

  // Results are of the text they were found in; while a new one is on its way
  // the old would point at the wrong places
  const same = got.of && got.of.text === st.text, matches = same ? got.matches : got.matches.length ? none : got.matches
  const wrong = st.pattern && (got.error || got.problem), text = got.of?.text || ''
  const goTo = (g) => { const v = view.current; v.dispatch({ selection: { anchor: g.from, head: g.to }, effects: EditorView.scrollIntoView(g.from, { y: 'center' }) }); v.focus() }
  const name = flavours.find(([f]) => f === st.flavour)[1]
  const rows = (s) => Math.min(8, s.split('\n').length)
  const flavour = (f) => change({ flavour: f, flags: [...new Set(st.flags + (f === 'javascript' ? 'g' : ''))].filter((x) => x in flags[f]).join('') })
  // Enter would add a line break to the pattern, which is hard to see
  const enter = (e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); view.current.focus() } }

  return html`<main class="regex"><div class="bar pad">
      <${Badge} kind="regex" /><div class="seg" role="group" aria-label="Flavour">${flavours.map(([f, l]) => html`<button type="button" key=${f} class=${f === st.flavour ? 'on' : ''} aria-pressed=${f === st.flavour} onClick=${() => flavour(f)}>${l}</button>`)}</div>
      ${got.version && same && html`<span class="faint small">${name} ${got.version}</span>`}
      <span class="sp"></span>
      <button type="button" class="b s" disabled=${!st.pattern} title=${`The same in a ${name} pad`} onClick=${() => newPad(st.flavour, '', inCode(st))}><${Icon} name="open" />Open as code</button>
      <button type="button" class="b s q only" aria-label="Save as a snippet" title="Save as a snippet" disabled=${!st.pattern} onClick=${() => open('save', { pad })}><${Icon} name="mark" /></button>
    </div>
    <div class="fields">
      <div class="fieldrow"><label for="pattern">Pattern</label><textarea id="pattern" class=${cx('in', got.error && st.pattern && 'wrongly')} rows=${rows(st.pattern)} value=${st.pattern} placeholder="(\\w+)@(\\w+)" spellcheck=${false} autocapitalize="off" autocomplete="off" title="Shift+Enter for a new line" onKeyDown=${enter} onInput=${(e) => change({ pattern: e.target.value })}></textarea>
        <div class="flags" role="group" aria-label="Flags">${Object.entries(flags[st.flavour]).map(([f, l]) => html`<button type="button" key=${f} aria-pressed=${st.flags.includes(f)} aria-label=${`${f}: ${l}`} title=${l} onClick=${() => change({ flags: st.flags.includes(f) ? st.flags.replace(f, '') : (f === 'u' ? st.flags.replace('v', '') : f === 'v' ? st.flags.replace('u', '') : st.flags) + f })}>${f}</button>`)}</div></div>
      ${st.replace !== null ? html`<div class="fieldrow"><label for="replace">Replace</label><textarea id="replace" ref=${first} class="in" rows=${rows(st.replace)} value=${st.replace} placeholder="With nothing" spellcheck=${false} autocapitalize="off" autocomplete="off" onKeyDown=${enter} onInput=${(e) => change({ replace: e.target.value })}></textarea><button type="button" class="b s q only" aria-label="Don’t replace" title="Don’t replace" onClick=${() => change({ replace: null })}><${Icon} name="x" /></button></div>`
        : html`<div><button type="button" class="tiny" onClick=${() => { replacing.current = true; change({ replace: '' }) }}>Replace the matches</button></div>`}
    </div>
    <${Split}>${[html`<${Subject} pad=${pad} text=${st.text} matches=${matches} view=${view} onText=${(text) => change({ text })} />`, html`<section class="pane output" aria-label="Matches">
      <div class="bar"><h2>Matches</h2>
        <span role="status" class=${cx('pill', wrong ? 'bad' : matches.length && 'ok')} hidden=${!st.pattern}>${busy && !same ? 'Trying…' : wrong ? (got.error ? 'Not a pattern' : 'Stopped') : `${got.more ? 'More than ' : ''}${plural(matches.length, 'match', 'matches')}`}</span></div>
      <div class="flow" tabindex="0">
        ${wrong && html`<div class="note bad" role="alert"><${Icon} name="alert" /><span class="wrap">${wrong[0].toUpperCase() + wrong.slice(1)}${/[.!?]$/.test(wrong) ? '' : '.'}</span></div>`}
        ${same && !wrong && got.replaced !== undefined && st.replace !== null && html`<div class="value"><div class="tools"><span class="faint small">replaced</span><button type="button" class="tiny" aria-label="Copy the result" title="Copy" onClick=${() => copy(got.replaced, 'Copied the result')}><${Icon} name="copy" /></button></div><pre class="out">${got.replaced}</pre></div>`}
        ${matches.slice(0, 200).map((m, i) => html`<div class="match" key=${i}><button type="button" title="Show it in the text" onClick=${() => goTo(m[0])}><span class="no">${i + 1}</span><code>${text.slice(m[0].from, m[0].to) || html`<span class="faint">empty</span>`}</code><span class="at">${m[0].from} to ${m[0].to}</span></button>
          ${m.length > 1 && html`<dl>${m.slice(1).map((g, n) => html`<dt key=${'t' + n}>${g.name || n + 1}</dt><dd key=${'d' + n} class=${g.from < 0 ? 'not' : ''}>${g.from < 0 ? 'not in this match' : g.to === g.from ? 'empty' : html`<code>${text.slice(g.from, g.to)}</code>`}</dd>`)}</dl>`}</div>`)}
        ${matches.length > 200 && html`<p class="faint small">The first 200 are listed. All ${matches.length.toLocaleString()} are marked in the text.</p>`}
        ${same && !wrong && !matches.length && st.pattern && html`<p class="muted">Nothing in the text matches.</p>`}
        ${!st.pattern && html`<h3 class="sheethead">Patterns in ${name}</h3><dl class="sheet">${[...sheet, ...own[st.flavour]].map(([p, l]) => html`<dt key=${p}><code>${p}</code></dt><dd key=${p + 'd'}>${l}</dd>`)}</dl>`}
      </div></section>`]}<//></main>`
}
const none = []
