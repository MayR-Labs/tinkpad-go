// Dialogs, the history drawer, menus and the toast
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import { html, cx, Icon, Badge, mod, alt, day, clock, took } from './lib.js'
import { api, del, post, put } from './api.js'
import { S, draw, shut, set, act, fail, open, newPad, padOf, kindOf, projectOf, say, tilde, code, native } from './state.js'
import { replace } from './editor.js'
import { Earlier } from './output.js'
import { patternOf } from './regex.js'

function Dialog({ title, children, foot, drawer, onClose = shut }) {
  const box = useRef(null)
  useLayoutEffect(() => {
    const before = document.activeElement
    const first = box.current.querySelector('[data-focus]') || box.current
    first.focus({ preventScroll: true })
    return () => before?.isConnected && before.focus({ preventScroll: true })
  }, [])
  const keys = (e) => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); return onClose() }
    if (e.key !== 'Tab') return
    const all = [...box.current.querySelectorAll('button, input, select, a[href]')].filter((x) => !x.disabled && x.offsetParent)
    const first = all[0], last = all[all.length - 1]
    if (e.shiftKey && (document.activeElement === first || document.activeElement === box.current)) { e.preventDefault(); last?.focus() } else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first?.focus() }
  }
  return html`<div class=${cx('scrim', drawer && 'right')} onMouseDown=${(e) => e.target === e.currentTarget && onClose()}><div class=${drawer ? 'drawer' : 'dlg'} role="dialog" aria-modal="true" aria-label=${title} tabindex="-1" ref=${box} onKeyDown=${keys}>
    <header><h2>${title}</h2><button type="button" class="b s q only" aria-label="Close" onClick=${onClose}><${Icon} name="x" /></button></header>
    <div class="bd">${children}</div>${foot && html`<footer>${foot}</footer>`}</div></div>`
}

const Confirm = ({ title, text, yes, danger, run }) => html`<${Dialog} title=${title} foot=${html`<button type="button" class="b" data-focus=${danger || undefined} onClick=${shut}>Cancel</button><button type="button" data-focus=${!danger || undefined} class=${cx('b p', danger && 'bad')} onClick=${() => { shut(); run() }}>${yes}</button>`}><p>${text}</p><//>`

// ---------- settings ----------

const accents = ['violet', 'cobalt', 'sky', 'teal', 'plum', 'slate']
const Seg = ({ value, options, onChange, label }) => html`<div class="seg" role="group" aria-label=${label}>${options.map(([v, l]) => html`<button type="button" key=${v} class=${v === value ? 'on' : ''} aria-pressed=${v === value} onClick=${() => onChange(v)}>${l}</button>`)}</div>`
const Row = ({ label, note, children }) => html`<div class="setting"><div><strong>${label}</strong>${note && html`<small>${note}</small>`}</div>${children}</div>`

function Program({ p }) {
  const [v, setV] = useState(S.settings.programs[p.lang] || '')
  const save = () => v.trim() !== (S.settings.programs[p.lang] || '') && set({ programs: { ...S.settings.programs, [p.lang]: v.trim() } })
  return html`<label class="setting"><strong>${p.name}</strong><input class="in" value=${v} spellcheck=${false} autocomplete="off" placeholder=${p.path || 'Not installed'} onInput=${(e) => setV(e.target.value)} onBlur=${save} onKeyDown=${(e) => e.key === 'Enter' && save()} /></label>`
}

// ---------- the version of a pad ----------

function Versions({ pad }) {
  const [v, setV] = useState(null), [where, setWhere] = useState(pad.project ? 'project' : 'pad'), [path, setPath] = useState('')
  const project = projectOf(pad)
  const load = () => api(`/pads/${pad.id}/versions`).then((v) => { setV(v); return v }, fail)
  useEffect(() => { load().then((v) => v && setWhere(v.pad ? 'pad' : v.project ? 'project' : v.settings ? 'settings' : project ? 'project' : 'pad')) }, [])
  const name = v?.name || S.programs[pad.id]?.name || ''
  const use = act(async (p) => { await put(`/pads/${pad.id}/program`, { for: where, path: p }); setPath(''); await load() })
  const now = v?.[where] || '', list = v?.programs || []
  // One that was typed, or is gone, is still the choice
  const all = now && !list.some((p) => p.path === now) ? [{ path: now, from: 'its path was typed' }, ...list] : list
  const inherits = { pad: project ? `What ${project.name} uses` : 'What all pads use', project: 'What all pads use', settings: 'Automatic' }[where]
  const auto = { pad: '', project: '', settings: v?.auto ? `The first that is found, now ${v.auto.version}` : 'The first that is found' }[where]
  const Choice = ({ p, on, label, note, fits }) => html`<button type="button" role="radio" aria-checked=${on} class=${cx('choice', on && 'on')} onClick=${() => !on && use(p)}><i></i><span><strong>${label}</strong>${note && html`<small class="cut" title=${note}>${note}</small>`}</span>${fits && html`<span class="pill ok">asked for</span>`}</button>`
  return html`<${Dialog} title=${name ? `${name} version` : 'Version'} foot=${html`<span class="faint small">Tinkpad doesn’t install versions. It lists the ones it finds here.</span>`}>
    <${Seg} label="Choose for" value=${where} options=${[['pad', 'This pad'], ...(project ? [['project', project.name]] : []), ['settings', 'All pads']]} onChange=${setWhere} />
    ${!v ? html`<p class="muted looking"><i class="spin"></i>Looking for versions…</p>` : html`<div class="choices" role="radiogroup" aria-label=${`${name} version`}>
      <${Choice} p="" on=${!now} label=${inherits} note=${auto} />
      ${all.map((p) => html`<${Choice} key=${p.path} p=${p.path} on=${p.path === now} label=${p.version || 'Another program'} note=${`${p.from}, ${tilde(p.path)}`} fits=${p.fits} />`)}</div>
      <form class="other" onSubmit=${(e) => { e.preventDefault(); use(path) }}><input class="in" aria-label="Path of another program" placeholder="Or the whole path of another" value=${path} onInput=${(e) => setPath(e.target.value)} spellcheck=${false} autocomplete="off" /><button class="b" disabled=${!path.trim()}>Use</button></form>`}
  <//>`
}

function Settings() {
  const s = S.settings, [programs, setPrograms] = useState([])
  useEffect(() => { api('/programs').then(setPrograms, fail) }, [])
  const end = () => open('confirm', { title: 'Stop Tinkpad?', text: 'Code that is still running stops too. Your pads are kept for the next time.', yes: 'Stop it', danger: true, run: act(() => post('/stop')) })
  return html`<${Dialog} title="Settings" foot=${html`<button type="button" class="b d" onClick=${end}><${Icon} name="power" />Stop Tinkpad</button><span class="sp"></span><span class="faint small">Tinkpad ${S.version}</span>`}>
    <${Row} label="Theme"><${Seg} label="Theme" value=${s.theme} options=${[['system', 'System'], ['light', 'Light'], ['dark', 'Dark']]} onChange=${(theme) => set({ theme })} /><//>
    <${Row} label="Colour"><div class="swatches">${accents.map((a) => html`<button type="button" key=${a} data-accent=${a} aria-label=${a} title=${a} aria-pressed=${s.accent === a} onClick=${() => set({ accent: a })}>${s.accent === a && html`<${Icon} name="check" />`}</button>`)}</div><//>
    <${Row} label="Text size"><div class="step"><button type="button" class="b s only" aria-label="Smaller" disabled=${s.font <= 10} onClick=${() => set({ font: s.font - 1 })}>−</button><span>${s.font}</span><button type="button" class="b s only" aria-label="Larger" disabled=${s.font >= 28} onClick=${() => set({ font: s.font + 1 })}>+</button></div><//>
    <${Row} label="Output"><${Seg} label="Where the output is" value=${s.layout} options=${[['auto', 'Automatic'], ['side', 'Beside'], ['below', 'Below']]} onChange=${(layout) => set({ layout })} /><//>
    <${Row} label="Wrap long lines"><button type="button" class=${cx('switch', s.wrap && 'on')} role="switch" aria-checked=${s.wrap} aria-label="Wrap long lines" onClick=${() => set({ wrap: !s.wrap })}></button><//>
    <${Row} label="Stop code after"><select class="in" aria-label="Stop code after" value=${String(s.timeout)} onChange=${(e) => set({ timeout: +e.target.value })}>${[[10, '10 seconds'], [30, '30 seconds'], [60, '1 minute'], [300, '5 minutes'], [1800, '30 minutes'], [0, 'Never'], ...([10, 30, 60, 300, 1800, 0].includes(s.timeout) ? [] : [[s.timeout, took(s.timeout * 1000)]])].map(([v, l]) => html`<option key=${v} value=${String(v)}>${l}</option>`)}</select><//>
    <${Row} label="Keep output in the history" note="Up to 256 KB of each run, on this computer"><button type="button" class=${cx('switch', s.keepOutput && 'on')} role="switch" aria-checked=${s.keepOutput} aria-label="Keep output in the history" onClick=${() => (s.keepOutput ? open('confirm', { title: 'Stop keeping output?', text: 'What earlier runs gave is deleted from the history. Their code stays.', yes: 'Delete it', danger: true, run: () => set({ keepOutput: false }) }) : set({ keepOutput: true }))}></button><//>
    <h3>Programs</h3><p class="muted small">Tinkpad finds these by itself. To use another version in every pad, write its whole path. A pad or a project can have its own: click the version above the code.</p>
    ${programs.map((p) => html`<${Program} key=${p.lang} p=${p} />`)}
    <h3>Keys</h3><dl class="keys">${[[mod + 'Enter', 'Run'], [mod + '.', 'Stop'], [mod + '/', 'Comment'], [mod + 'F', 'Find in the code'], [native ? '⌘T' : alt + 'N', 'New pad'], [native ? '⌘W' : alt + 'W', 'Close the pad'], [native ? '⇧⌘T' : alt + 'R', 'Reopen the last one closed'], [alt + '1 to 9', 'Go to a pad'], [alt + 'H', 'History'], [alt + 'S', 'Snippets']].map(([k, l]) => html`<div key=${k}><dt><kbd>${k}</kbd></dt><dd>${l}</dd></div>`)}</dl>
  <//>`
}

// ---------- history ----------

// What an entry gave is asked for when it is opened
function Given({ e }) {
  const [kept, setKept] = useState(null)
  useEffect(() => { api(`/history/${e.id}`).then(setKept, () => setKept({ events: [], gone: true })) }, [e.id])
  if (!kept || kept.gone) return kept && html`<p class="faint small">Its output is gone.</p>`
  return html`<${Earlier} id=${e.id} kept=${kept} root=${S.projects.find((p) => p.id === e.project)?.root} />`
}

function History() {
  const [list, setList] = useState(null), [q, setQ] = useState(''), [at, setAt] = useState(null)
  useEffect(() => { api('/history').then(setList, fail) }, [])
  const found = (list || []).filter((e) => !q || (e.code + ' ' + (e.projectName || '') + ' ' + e.kind).toLowerCase().includes(q.toLowerCase()))
  const remove = act(async (e) => { await del(`/history/${e.id}`); setList(list.filter((x) => x !== e)) })
  const fits = (e) => S.projects.some((p) => p.id === e.project && p.kinds.includes(e.kind))
  const use = (e) => {
    shut()
    const project = e.project && fits(e) ? e.project : ''
    newPad(e.project && !project ? { node: 'javascript', laravel: 'php', django: 'python' }[e.kind] || e.kind : e.kind, project, e.code)
  }
  const here = (e) => { shut(); setTimeout(() => replace(e.code)); say('Undo brings your code back') }
  const all = () => open('confirm', { title: 'Delete the whole history?', text: 'Your open pads stay as they are.', yes: 'Delete it', danger: true, run: act(() => del('/history')) })
  let last = ''
  const pad = padOf()
  return html`<${Dialog} drawer title="History" foot=${list?.length > 0 && html`<span class="faint small">The last 200 runs, on this computer</span><span class="sp"></span><button type="button" class="b s q" onClick=${all}>Delete all</button>`}>
    <div class="find"><${Icon} name="search" /><input class="in" data-focus aria-label="Search the history" placeholder="Search" value=${q} onInput=${(e) => setQ(e.target.value)} /></div>
    ${list && !found.length && html`<p class="muted">${q ? 'Nothing matches.' : 'What you run is kept here.'}</p>`}
    ${found.map((e) => {
      const d = day(e.at), head = d !== last
      last = d
      return html`${head && html`<h3 key=${d}>${d}</h3>`}<div key=${e.id} class=${cx('past', at === e.id && 'on')}><button type="button" class="main" aria-expanded=${at === e.id} onClick=${() => setAt(at === e.id ? null : e.id)}><${Badge} kind=${e.kind} /><pre>${at === e.id ? e.code : e.code.trim().split('\n').slice(0, 3).join('\n')}</pre></button>
        ${at === e.id && e.output && html`<${Given} e=${e} />`}
        <div class="foot"><span class="faint small cut">${clock(e.at)}, ${e.reason === 'done' ? took(e.ms) : { failed: 'failed', stopped: 'stopped', timeout: 'out of time', output: 'stopped' }[e.reason]}${e.version ? `, ${e.version}` : ''}${e.projectName ? `, in ${e.projectName}` : `, ${kindOf(e.kind)?.name}`}</span><span class="sp"></span>
          ${pad?.kind === e.kind && (pad.project || '') === (e.project || '') && html`<button type="button" class="tiny" onClick=${() => here(e)}>Use here</button>`}<button type="button" class="tiny" onClick=${() => use(e)}>New pad</button><button type="button" class="tiny" aria-label="Delete" title="Delete" onClick=${() => remove(e)}><${Icon} name="trash" /></button></div></div>`
    })}
  <//>`
}

// ---------- snippets ----------

const folderOf = { laravel: '.laravel.php', django: '.django.py', javascript: '.js', node: '.js', php: '.php', python: '.py', dart: '.dart', go: '.go', regex: '.regex.json' }

function Save({ pad }) {
  const project = projectOf(pad)
  const [name, setName] = useState(pad.title || ''), [own, setOwn] = useState(!project), [there, setThere] = useState(false), [wrong, setWrong] = useState('')
  const save = async (e) => {
    e.preventDefault()
    setWrong('')
    try {
      await post('/snippets', { project: own ? '' : project.id, name, kind: pad.kind, code: code[pad.id] || '', replace: there })
      shut()
      say(own ? 'Saved for you' : `Saved in ${project.name}`)
    } catch (e) {
      if (e.code === 'exists') return setThere(true)
      e.status === 422 ? setWrong(e.message[0].toUpperCase() + e.message.slice(1)) : fail(e)
    }
  }
  const change = (f) => (v) => { f(v); setThere(false) }
  return html`<form onSubmit=${save}><${Dialog} title="Save as a snippet" foot=${html`<button type="button" class="b" onClick=${shut}>Cancel</button><button class=${cx('b p', there && 'bad')} disabled=${!name.trim()}>${there ? 'Replace it' : 'Save'}</button>`}>
    <label class="field"><strong>Name</strong><input class="in" data-focus maxlength="80" placeholder="Top customers" value=${name} onInput=${(e) => change(setName)(e.target.value)} /></label>
    ${project && html`<div class="field"><strong>Where</strong><${Seg} label="Where" value=${own} options=${[[false, `In ${project.name}`], [true, 'Only for me']]} onChange=${change(setOwn)} /></div>`}
    <p class="muted small wrap">${own ? 'It is kept in Tinkpad’s folder, for every project.' : html`It is a file in the project, so git can share it: <code>.tinkpad/${name.trim() || 'name'}${folderOf[pad.kind]}</code>`}</p>
    ${there && html`<div class="note warn"><${Icon} name="alert" /><span>There is a snippet with this name already.</span></div>`}
    ${wrong && html`<p class="bad" role="alert">${wrong}.</p>`}
  <//></form>`
}

function Snippets() {
  const pad = padOf(), project = projectOf(pad)
  const [all, setAll] = useState(null), [q, setQ] = useState(''), [at, setAt] = useState(null)
  const load = () => api(`/snippets?project=${project?.id || ''}`).then(setAll, fail)
  useEffect(() => { load() }, [])
  const found = (list) => list.filter((s) => !q || (s.name + ' ' + s.code).toLowerCase().includes(q.toLowerCase()))
  // Where a snippet can run: in this project if it has pads of its kind
  const place = (s) => {
    const kinds = project?.kinds || [], kind = s.kind === 'javascript' && kinds.includes('node') ? 'node' : s.kind
    if (kinds.includes(kind)) return [kind, project.id]
    return [{ laravel: 'php', django: 'python' }[kind] || kind, '']
  }
  const add = (s) => {
    const [kind, id] = place(s)
    shut()
    newPad(kind, id, s.code, { title: s.name })
    if (kind !== s.kind && kind !== 'node') say(`It was saved in a ${kindOf(s.kind)?.name} project. Open it from one to use its models.`)
  }
  const here = (s) => { shut(); setTimeout(() => replace(s.code)); say('Undo brings your code back') }
  // A regex pad has no single text to undo in, so its snippets open in a pad of their own
  const fits = (s) => { const [kind, id] = place(s); return kind !== 'regex' && pad?.kind === kind && (pad.project || '') === id }
  const remove = (s, id) => open('confirm', { title: `Delete ${s.name}?`, text: id ? `The file .tinkpad/${s.file} is deleted from ${project.name}.` : 'It is deleted for good.', yes: 'Delete it', danger: true, run: act(async () => { await del(`/snippets/${encodeURIComponent(s.file)}?project=${id}`); open('snippets') }) })
  const Group = ({ title, list, id, empty }) => html`<h3>${title}</h3>${!list.length && html`<p class="muted small">${q ? 'Nothing matches.' : empty}</p>`}
    ${list.map((s) => { const key = id + '/' + s.file, on = at === key; return html`<div key=${key} class=${cx('past', on && 'on')}><button type="button" class="main" aria-expanded=${on} onClick=${() => setAt(on ? null : key)}><${Badge} kind=${s.kind} /><span class="grow"><strong>${s.name}</strong><pre>${s.kind === 'regex' ? patternOf(s.code) : on ? s.code : s.code.trim().split('\n').slice(0, 2).join('\n')}</pre></span></button>
      <div class="foot"><span class="sp"></span>${fits(s) && html`<button type="button" class="tiny" onClick=${() => here(s)}>Use here</button>`}<button type="button" class="tiny" onClick=${() => add(s)}>New pad</button><button type="button" class="tiny" aria-label=${`Delete ${s.name}`} title="Delete" onClick=${() => remove(s, id)}><${Icon} name="trash" /></button></div></div>` })}`
  return html`<${Dialog} drawer title="Snippets" foot=${pad?.kind && html`<span class="faint small">Opening one doesn’t run it</span><span class="sp"></span><button type="button" class="b s" onClick=${() => open('save', { pad })}><${Icon} name="mark" />Save this pad</button>`}>
    <div class="find"><${Icon} name="search" /><input class="in" data-focus aria-label="Search the snippets" placeholder="Search" value=${q} onInput=${(e) => setQ(e.target.value)} /></div>
    ${all?.problem && html`<div class="note warn"><${Icon} name="alert" /><span class="wrap">The project’s snippets can’t be read: ${all.problem}</span></div>`}
    ${all && project && html`<${Group} title=${`In ${project.name}`} list=${found(all.project)} id=${project.id} empty="None yet. Those you save here are files in .tinkpad, which git can share." />`}
    ${all && html`<${Group} title="Only yours" list=${found(all.mine)} id="" empty="None yet. Save a pad you want to have again." />`}
  <//>`
}

export const Over = () => {
  const o = S.over
  if (!o) return null
  if (o.kind === 'confirm') return html`<${Confirm} key="confirm" ...${o} />`
  if (o.kind === 'versions') return html`<${Versions} key="versions" pad=${o.pad} />`
  if (o.kind === 'save') return html`<${Save} key="save" pad=${o.pad} />`
  if (o.kind === 'snippets') return html`<${Snippets} key="snippets" />`
  return o.kind === 'settings' ? html`<${Settings} key="settings" />` : html`<${History} key="history" />`
}

// ---------- menu and toast ----------

export function Menu() {
  const box = useRef(null), m = S.menu
  const close = (back = true) => { S.menu = null; draw(); if (back === true) m?.from?.focus?.({ preventScroll: true }) }
  useEffect(() => {
    if (!m) return
    const el = box.current, r = el.getBoundingClientRect()
    el.style.left = Math.max(8, Math.min(m.x, innerWidth - r.width - 8)) + 'px'
    el.style.top = Math.max(8, Math.min(m.y, innerHeight - r.height - 8)) + 'px'
    el.querySelector('button')?.focus()
    const away = (e) => { if (!el.contains(e.target)) close(false) }
    addEventListener('mousedown', away, true)
    addEventListener('resize', close)
    return () => { removeEventListener('mousedown', away, true); removeEventListener('resize', close) }
  }, [m])
  if (!m) return null
  const keys = (e) => {
    const all = [...box.current.querySelectorAll('button')], i = all.indexOf(document.activeElement)
    const to = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: all.length - 1 }[e.key]
    if (to !== undefined) { e.preventDefault(); all[(to + all.length) % all.length]?.focus() }
    if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); e.stopPropagation(); close() }
  }
  return html`<div class="menu" role="menu" ref=${box} onKeyDown=${keys}>${m.items.map((it, i) => (it === '-' ? html`<hr key=${i} />` : html`<button type="button" key=${i} role="menuitem" onClick=${() => { close(false); act(it.run)() }}>${it.badge ? html`<${Badge} kind=${it.badge} />` : html`<${Icon} name=${it.icon} />`}<span>${it.label}</span>${it.note && html`<small class="cut">${it.note}</small>`}${it.on && html`<${Icon} name="check" />`}</button>`))}</div>`
}

export const Toast = () => {
  const t = S.toast
  return html`<div id="toast" class=${cx(t && 'on', t?.bad && 'bad')} role="status" aria-live="polite">${t && html`<span>${t.text}</span>${t.undo && html`<button type="button" onClick=${() => t.undo()}>Undo</button>`}<button type="button" class="x" aria-label="Dismiss" onClick=${() => { S.toast = null; draw() }}><${Icon} name="x" /></button>`}</div>`
}
