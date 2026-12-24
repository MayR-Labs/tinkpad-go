// A pad without a language: choose one, or a project
import { useEffect, useState } from 'preact/hooks'
import { html, Icon, Badge } from './lib.js'
import { api, post } from './api.js'
import { S, act, fail, newPad, setKind, kindOf, tilde, reopen, menu, open, native } from './state.js'
import { del } from './api.js'

export function Start({ pad }) {
  const [programs, setPrograms] = useState(null), [path, setPath] = useState(''), [wrong, setWrong] = useState(''), [busy, setBusy] = useState(false)
  useEffect(() => { api('/programs').then(setPrograms, fail) }, [])
  const pick = (kind, project = '') => (pad ? setKind(pad.id, kind, project) : newPad(kind, project))
  const choose = act(async () => { const folder = await native('folder'); if (folder) { setPath(tilde(folder)); await add(folder) } })
  const add = async (path) => {
    setBusy(true)
    setWrong('')
    try { const p = await post('/projects', { path }); pick(p.kinds[0], p.id) } catch (e) { e.status === 422 ? setWrong(e.message[0].toUpperCase() + e.message.slice(1)) : fail(e) }
    setBusy(false)
  }
  const forget = (p) => open('confirm', { title: `Take ${p.name} off the list?`, text: 'Its pads close. The project itself isn’t touched.', yes: 'Take it off', run: act(() => del(`/projects/${p.id}`)) })
  return html`<main class="start"><div class="col">
    <h1>What do you want to try?</h1>
    <div class="langs">${S.kinds.filter((k) => !k.project).map((k, i) => {
      const p = programs?.find((x) => x.lang === k.lang)
      return html`<button type="button" key=${k.id} data-focus=${i === 0 || undefined} onClick=${() => pick(k.id)}><${Badge} kind=${k.id} big /><strong>${k.name}</strong><small class=${p?.problem ? 'off' : ''}>${!k.lang ? 'Try a pattern' : !p ? '\u00a0' : p.missing ? 'Not installed' : p.problem ? 'Too old' : `${p.name === k.name ? '' : p.name + ' '}${p.version}`}</small></button>`
    })}</div>
    <h2>Your projects</h2>
    ${S.projects.length ? html`<ul class="projects">${S.projects.map((p) => html`<li key=${p.id}><button type="button" class="main" onClick=${() => pick(p.kinds[0], p.id)}><${Badge} kind=${p.kinds[0]} /><span><strong class="cut">${p.name}</strong><small class="cut">${tilde(p.root)}</small></span></button>
      ${p.kinds.slice(1).map((k) => html`<button type="button" class="b s" key=${k} title=${`${kindOf(k)?.name} pad in ${p.name}`} onClick=${() => pick(k, p.id)}>${kindOf(k)?.name}</button>`)}
      <button type="button" class="b s q only" aria-label=${`Take ${p.name} off the list`} title="Take off the list" onClick=${() => forget(p)}><${Icon} name="x" /></button></li>`)}</ul>` : html`<p class="muted">${native ? html`Choose a project’s folder, or run <code>tinkpad</code> in it,` : html`Run <code>tinkpad</code> in a project’s folder`} and it opens here, ready to use the project’s code.</p>`}
    <form onSubmit=${(e) => { e.preventDefault(); add(path) }}>${native && html`<button type="button" class="b" disabled=${busy} onClick=${choose}><${Icon} name="folder" />Choose a folder</button>`}<input class="in" id="path" aria-label="Folder of a project" placeholder="Or type a project’s folder, like ~/code/shop" value=${path} onInput=${(e) => setPath(e.target.value)} spellcheck=${false} autocomplete="off" /><button class="b" disabled=${busy || !path.trim()}>Open</button></form>
    ${wrong && html`<p class="bad" role="alert">${wrong}.</p>`}
    ${S.closed.length > 0 && html`<h2>Closed lately</h2><ul class="projects">${S.closed.slice(0, 5).map((p) => html`<li key=${p.id}><button type="button" class="main" onClick=${() => reopen(p.id)}><${Badge} kind=${p.kind} /><span class="cut mono">${p.title || p.start.split('\n')[0]}</span></button></li>`)}</ul>`}
  </div></main>`
}
