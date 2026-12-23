import { render } from 'preact'
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import { html, cx, Icon, Badge, Mark, mod, alt } from './lib.js'
import { S, onDraw, draw, start, show, menu, open, shut, newPad, closePad, reopen, rename, setKind, move, run, stop, padOf, projectOf, kindOf, nameOf, title, findProgram, choose, copy, code } from './state.js'
import { mount, edit, mark, setWrap, focus } from './editor.js'
import { Output } from './output.js'
import { Start } from './start.js'
import { Over, Menu, Toast } from './dialogs.js'
import './style.css'

// ---------- tabs ----------

function Tab({ pad }) {
  const [naming, setNaming] = useState(false), [over, setOver] = useState(false)
  const el = useRef(null), on = S.at === pad.id, r = S.runs[pad.id], name = nameOf(pad)
  useLayoutEffect(() => { if (on) el.current?.scrollIntoView({ block: 'nearest', inline: 'nearest' }) }, [on])
  const done = (e) => { if (naming) { setNaming(false); if (e.target.value !== pad.title) rename(pad.id, e.target.value) } }
  const items = () => [
    { icon: 'pen', label: 'Rename', run: () => setNaming(true) },
    { icon: 'copy', label: 'Duplicate', run: () => newPad(pad.kind, pad.project || '', code[pad.id] || '', { program: pad.program }) },
    pad.kind && { icon: 'mark', label: 'Save as a snippet', run: () => open('save', { pad }) },
    '-',
    { icon: 'x', label: 'Close', run: () => closePad(pad.id) },
    S.pads.length > 1 && { icon: 'x', label: 'Close the others', run: async () => { show(pad.id); for (const p of S.pads.filter((p) => p !== pad)) await closePad(p.id) } },
    S.closed.length > 0 && { icon: 'undo', label: 'Reopen a closed pad', run: () => reopen() },
  ]
  if (naming) return html`<div class="tab on"><${Badge} kind=${pad.kind} /><input class="name" aria-label="Name of the pad" value=${pad.title || ''} placeholder=${name} maxlength="80" ref=${(i) => i && !i.dataset.f && ((i.dataset.f = 1), i.focus(), i.select())} onBlur=${done} onKeyDown=${(e) => { if (e.key === 'Enter') done(e); if (e.key === 'Escape') setNaming(false) }} /></div>`
  return html`<div class=${cx('tab', on && 'on', over && 'over')} ref=${el} draggable="true" onContextMenu=${(e) => menu(e, items())}
    onDragStart=${(e) => { e.dataTransfer.setData('text/tinkpad', pad.id); e.dataTransfer.effectAllowed = 'move' }} onDragOver=${(e) => { if (e.dataTransfer.types.includes('text/tinkpad')) { e.preventDefault(); setOver(true) } }} onDragLeave=${() => setOver(false)}
    onDrop=${(e) => { setOver(false); const id = e.dataTransfer.getData('text/tinkpad'); if (id && id !== pad.id) { e.preventDefault(); move(id, pad.id) } }}>
    <button type="button" role="tab" aria-selected=${on} title=${projectOf(pad)?.root || name} onClick=${() => show(pad.id)} onDblClick=${() => setNaming(true)} onAuxClick=${(e) => e.button === 1 && closePad(pad.id)}>
      ${r?.running ? html`<i class="spin"></i>` : html`<${Badge} kind=${pad.kind} />`}<span class="cut">${name}</span></button>
    <button type="button" class="x" aria-label=${`Close ${name}`} onClick=${() => closePad(pad.id)}><${Icon} name="x" /></button>
  </div>`
}

const Top = () => html`<header class="top">
  <div class="logo" title=${`Tinkpad ${S.version}`}><${Mark} /></div>
  <div class="tabs" role="tablist" aria-label="Pads" onDragOver=${(e) => e.dataTransfer.types.includes('text/tinkpad') && e.preventDefault()} onDrop=${(e) => { const id = e.dataTransfer.getData('text/tinkpad'); if (id && !e.defaultPrevented) move(id, null) }}>${S.pads.map((p) => html`<${Tab} key=${p.id} pad=${p} />`)}
    <button type="button" class="b s q only add" aria-label="New pad" title=${`New pad (${alt}N)`} onClick=${() => newPad()}><${Icon} name="plus" /></button></div>
  <button type="button" class="b s q only" aria-label="Snippets" title=${`Snippets (${alt}S)`} onClick=${() => open('snippets')}><${Icon} name="marks" /></button>
  <button type="button" class="b s q only" aria-label="History" title=${`History (${alt}H)`} onClick=${() => open('history')}><${Icon} name="hist" /></button>
  <button type="button" class="b s q only" aria-label="Settings" title="Settings" onClick=${() => open('settings')}><${Icon} name="gear" /></button>
</header>`

// ---------- a pad ----------

function kinds(e, pad) {
  const project = projectOf(pad)
  const item = (kind, p) => ({ badge: kind, label: kindOf(kind)?.name, note: p ? `in ${p.name}` : '', on: pad.kind === kind && (pad.project || '') === (p?.id || ''), run: () => setKind(pad.id, kind, p?.id || '') })
  const others = S.projects.filter((p) => p !== project).slice(0, 6)
  menu(e, [
    ...(project ? [...project.kinds.map((k) => item(k, project)), '-'] : []),
    ...S.kinds.filter((k) => !k.project).map((k) => item(k.id)),
    ...(others.length ? ['-', ...others.map((p) => item(p.kinds[0], p))] : []),
  ])
}

function Bar({ pad }) {
  const project = projectOf(pad), program = S.programs[pad.id], running = S.runs[pad.id]?.running
  return html`<div class="bar pad">
    ${running ? html`<button type="button" class="b p bad run" onClick=${() => stop()}><${Icon} name="stop" />Stop</button>` : html`<button type="button" class="b p run" disabled=${!!program?.problem} title=${`Run (${mod}Enter)`} onClick=${() => run()}><${Icon} name="play" />Run</button>`}
    <button type="button" class="b kind" aria-haspopup="menu" disabled=${running} onClick=${(e) => kinds(e, pad)}><${Badge} kind=${pad.kind} />${kindOf(pad.kind)?.name}<${Icon} name="caret" /></button>
    ${project && html`<button type="button" class="where" title=${`${project.root}\nClick to copy`} onClick=${() => copy(project.root, 'Copied the path')}><${Icon} name="folder" /><span class="cut">${project.name}</span></button>`}
    ${project?.live && html`<span class=${cx('pill', project.live.production ? 'bad' : 'warn')} title=${project.live.why}>${project.live.production ? 'production' : 'remote database'}</span>`}
    ${project?.flutter && pad.kind === 'dart' && html`<span class="pill" title="Code that uses package:flutter or dart:ui needs the Flutter engine, which a pad doesn’t have">without Flutter</span>`}
    <span class="sp"></span>
    ${program?.note && html`<span class="pill warn asks" title=${program.note}><span class="cut">${program.note}</span></span>`}
    ${program?.note && program.wanted && html`<button type="button" class="b s" title=${`${program.wanted.path}\nFor every ${program.name} pad of ${project.name}`} disabled=${running} onClick=${() => choose(pad.id, 'project', program.wanted.path)}>Use ${program.wanted.version}</button>`}
    ${program?.version && html`<button type="button" class="version" title=${`${program.path}\nClick to choose another version`} disabled=${running} onClick=${() => open('versions', { pad })}><span class="cut">${program.name} ${program.version}</span><${Icon} name="caret" /></button>`}
    <button type="button" class="b s q only" aria-label="Save as a snippet" title="Save as a snippet" onClick=${() => open('save', { pad })}><${Icon} name="mark" /></button>
  </div>`
}

function Missing({ pad, program }) {
  return html`<div class="missing" role="alert"><h2>${program.missing ? `${program.name} isn’t installed` : `Tinkpad can’t run this`}</h2>
    ${!program.missing && html`<p>${program.problem[0].toUpperCase() + program.problem.slice(1)}.</p>`}
    ${program.hints?.length > 0 && html`<p class="muted">Run this in a terminal:</p>${program.hints.map((h) => html`<div class="cmd" key=${h.command}><code>${h.command}</code><button type="button" class="b s" onClick=${() => copy(h.command, 'Copied the command')}><${Icon} name="copy" />Copy</button></div>`)}`}
    ${program.url && html`<p class="muted">${program.hints?.length ? 'Or get it from' : 'Get it from'} <a href=${program.url} target="_blank" rel="noreferrer">${program.url.replace('https://', '').replace(/\/$/, '')}</a></p>`}
    <div><button type="button" class="b" disabled=${program.loading} onClick=${() => findProgram(pad.id, true)}><${Icon} name="refresh" />${program.loading ? 'Looking…' : 'Look again'}</button> <button type="button" class="b q" onClick=${() => open('versions', { pad })}>Choose the program</button></div>
  </div>`
}

function Editor({ pad }) {
  const box = useRef(null), r = S.runs[pad.id]
  useLayoutEffect(() => mount(box.current), [])
  useLayoutEffect(() => { edit(pad.id, pad.kind) }, [pad.id, pad.kind])
  useEffect(() => setWrap(S.settings.wrap), [S.settings.wrap])
  const wrong = r && !r.running ? r.events.findLast((e) => e.t === 'error' && !e.data.mild)?.data.trace?.find((f) => f.pad)?.line : 0
  useEffect(() => { mark(wrong) }, [pad.id, r?.id, wrong])
  return html`<section class="pane code" aria-label="Code" ref=${box}></section>`
}

// Split has a divider that can be dragged, or moved with the arrow keys
function Split({ children }) {
  const box = useRef(null), [at, setAt] = useState(() => +localStorage.getItem('tinkpad-split') || 52)
  const put = (v) => { v = Math.max(18, Math.min(82, v)); setAt(v); localStorage.setItem('tinkpad-split', v) }
  const side = () => getComputedStyle(box.current).flexDirection === 'row'
  const drag = (e) => {
    e.preventDefault()
    const el = e.currentTarget, r = box.current.getBoundingClientRect(), across = side()
    el.setPointerCapture(e.pointerId)
    const go = (m) => put(across ? ((m.clientX - r.left) / r.width) * 100 : ((m.clientY - r.top) / r.height) * 100)
    const end = () => { el.removeEventListener('pointermove', go); el.removeEventListener('pointerup', end); el.removeEventListener('pointercancel', end) }
    el.addEventListener('pointermove', go); el.addEventListener('pointerup', end); el.addEventListener('pointercancel', end)
  }
  const keys = (e) => { const d = { ArrowLeft: -3, ArrowUp: -3, ArrowRight: 3, ArrowDown: 3 }[e.key]; if (d) { e.preventDefault(); put(at + d) } }
  return html`<div class=${cx('split', S.settings.layout)} ref=${box}><div class="half" style=${{ flexBasis: at + '%' }}>${children[0]}</div><div class="divide" role="separator" tabindex="0" aria-label="Size of the code" aria-valuenow=${Math.round(at)} aria-valuemin="18" aria-valuemax="82" onPointerDown=${drag} onDblClick=${() => put(52)} onKeyDown=${keys}></div><div class="half rest">${children[1]}</div></div>`
}

function Pad({ pad }) {
  const program = S.programs[pad.id]
  return html`<main><${Bar} pad=${pad} /><${Split}>${[html`<${Editor} pad=${pad} />`, program?.problem ? html`<section class="pane output"><${Missing} pad=${pad} program=${program} /></section>` : html`<${Output} pad=${pad} root=${projectOf(pad)?.root} />`]}<//></main>`
}

// ---------- the page ----------

const Locked = () => html`<div class="gate"><div class="logo"><${Mark} /></div><h1>${S.ready ? 'Tinkpad was started again' : 'Open Tinkpad from a terminal'}</h1><p>${S.ready ? 'This tab belongs to the one before.' : 'Only a link made for you can open it, so other programs can’t run code here.'} Run this for a new tab:</p><div class="cmd"><code>tinkpad</code><button type="button" class="b s" onClick=${() => copy('tinkpad')}><${Icon} name="copy" />Copy</button></div></div>`

function App() {
  const [, again] = useState(0)
  useLayoutEffect(() => { onDraw(() => again((n) => n + 1)); start() }, [])
  useEffect(() => { document.title = title() })
  if (S.locked) return html`<${Locked} /><${Toast} />`
  if (!S.ready) return S.offline ? html`<div class="gate"><div class="logo"><${Mark} /></div><h1>Tinkpad isn’t running</h1><p>Run <code>tinkpad</code> in a terminal to start it.</p></div>` : null
  const pad = padOf()
  return html`<div class="app"><${Top} />
    ${S.offline && html`<div class="guard" role="status">Tinkpad stopped. <span>Run <code>tinkpad</code> in a terminal to start it again. What you type here isn’t saved until then.</span></div>`}
    ${!pad?.kind ? html`<${Start} key=${pad?.id} pad=${pad} />` : html`<${Pad} pad=${pad} />`}</div>
    <${Over} /><${Menu} /><${Toast} />`
}

// Browsers keep Ctrl+T and Ctrl+W to themselves, so tabs use Alt
addEventListener('keydown', (e) => {
  if (e.defaultPrevented || !S.ready || S.locked) return
  if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && !S.over) { e.preventDefault(); return void run() }
  if ((e.metaKey || e.ctrlKey) && e.key === '.' && !S.over) { e.preventDefault(); return void stop() }
  if (!e.altKey || e.metaKey || e.ctrlKey || e.shiftKey) return
  const n = e.code.match(/^Digit([1-9])$/)
  const go = n ? () => S.pads[n[1] - 1] && show(S.pads[n[1] - 1].id) : { KeyN: () => newPad(), KeyW: () => S.at && closePad(S.at), KeyS: () => (S.over?.kind === 'snippets' ? shut() : open('snippets')), KeyH: () => (S.over?.kind === 'history' ? shut() : open('history')), KeyR: () => reopen() }[e.code]
  if (go) { e.preventDefault(); go() }
}, true)
addEventListener('hashchange', () => location.hash.startsWith('#code=') && location.reload()) // a new link in an old tab
addEventListener('dragover', (e) => e.preventDefault())
addEventListener('drop', (e) => e.preventDefault()) // a dropped file would replace the page

render(html`<${App} />`, document.getElementById('app'))
