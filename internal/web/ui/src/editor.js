// The code editor. Each pad keeps its own state, so undo and the cursor
// survive switching tabs.
import { Compartment, EditorState, StateEffect, StateField, Prec } from '@codemirror/state'
import { Decoration, EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter, drawSelection, placeholder, highlightSpecialChars, rectangularSelection } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab, toggleComment } from '@codemirror/commands'
import { bracketMatching, HighlightStyle, indentOnInput, indentUnit, syntaxHighlighting, StreamLanguage } from '@codemirror/language'
import { autocompletion, closeCompletion, closeBrackets, closeBracketsKeymap, completeAnyWord, completionKeymap } from '@codemirror/autocomplete'
import { highlightSelectionMatches, searchKeymap } from '@codemirror/search'
import { javascript } from '@codemirror/lang-javascript'
import { php } from '@codemirror/lang-php'
import { python } from '@codemirror/lang-python'
import { dart } from '@codemirror/legacy-modes/mode/clike'
import { go } from '@codemirror/legacy-modes/mode/go'
import { tags as t } from '@lezer/highlight'
import { hints } from './lib.js'
import { S, code, onCode, typed, run, stop, say } from './state.js'

// Words already in the pad. JavaScript and Python know their own names, so
// there it only helps after a dot.
const words = EditorState.languageData.of(() => [{ autocomplete: completeAnyWord }])
const members = EditorState.languageData.of(() => [{ autocomplete: (c) => (c.matchBefore(/\.\w+$/) ? completeAnyWord(c) : null) }])
const js = () => [javascript({ typescript: true }), indentUnit.of('  '), members]
const phpPad = () => [php({ plain: true }), indentUnit.of('    '), words]
const py = () => [python(), indentUnit.of('    '), members]
const languages = { javascript: js, node: js, php: phpPad, laravel: phpPad, python: py, django: py, dart: () => [StreamLanguage.define(dart), indentUnit.of('  '), words], go: () => [StreamLanguage.define(go), indentUnit.of('\t'), words] }

const colors = HighlightStyle.define([
  { tag: [t.keyword, t.operatorKeyword, t.modifier, t.controlKeyword, t.self], class: 'c-k' },
  { tag: [t.string, t.special(t.string), t.regexp, t.escape], class: 'c-s' },
  { tag: [t.number, t.bool, t.null, t.atom], class: 'c-n' },
  { tag: [t.comment, t.meta], class: 'c-c' },
  { tag: [t.function(t.variableName), t.function(t.propertyName), t.function(t.definition(t.variableName))], class: 'c-f' },
  { tag: [t.typeName, t.className, t.namespace], class: 'c-t' },
  { tag: t.invalid, class: 'c-x' },
])

// The line an error came from
const markLine = StateEffect.define()
const wrong = Decoration.line({ class: 'cm-wrong' })
const marks = StateField.define({
  create: () => Decoration.none,
  update(v, tr) {
    if (tr.docChanged) v = Decoration.none
    for (const e of tr.effects) if (e.is(markLine)) v = e.value && e.value <= tr.state.doc.lines ? Decoration.set([wrong.range(tr.state.doc.line(e.value).from)]) : Decoration.none
    return v
  },
  provide: (f) => EditorView.decorations.from(f),
})

const wrap = new Compartment()
const states = new Map() // pad -> { state, kind, scroll }
let view, at = null

const nonce = document.querySelector('meta[name=csp-nonce]').content
const keys = Prec.highest(keymap.of([
  { key: 'Mod-Enter', run: (v) => (closeCompletion(v), run(), true) },
  { key: 'Mod-.', run: () => (stop(), true) },
  { key: 'Mod-s', run: () => (say('Pads save themselves. The bookmark keeps one as a snippet.'), true), preventDefault: true },
  { key: 'Mod-/', run: toggleComment },
]))

function make(id, kind, doc) {
  return EditorState.create({
    doc,
    extensions: [
      keys, EditorView.cspNonce.of(nonce), lineNumbers(), highlightActiveLine(), highlightActiveLineGutter(), highlightSpecialChars(), history(), drawSelection(), rectangularSelection(), EditorState.allowMultipleSelections.of(true),
      indentOnInput(), bracketMatching(), closeBrackets(), autocompletion({ icons: false }), highlightSelectionMatches(), syntaxHighlighting(colors), marks,
      wrap.of(S.settings.wrap ? EditorView.lineWrapping : []), placeholder(hints[kind] || ''), languages[kind]?.() || [],
      EditorView.contentAttributes.of({ 'aria-label': 'Code' }),
      keymap.of([...closeBracketsKeymap, ...completionKeymap, ...searchKeymap, ...historyKeymap, ...defaultKeymap, indentWithTab]),
      EditorView.updateListener.of((u) => { if (u.docChanged && !u.transactions.some((tr) => tr.isUserEvent('tinkpad'))) typed(id, u.state.doc.toString()) }),
    ],
  })
}

const replacing = (state, text) => ({ changes: { from: 0, to: state.doc.length, insert: text }, userEvent: 'tinkpad' })

onCode((id, text) => { // changed in another window
  if (id === at && view) return view.dispatch(replacing(view.state, text))
  const s = states.get(id)
  if (s) s.state = s.state.update(replacing(s.state, text)).state
})

// mount puts the editor in an element; edit shows a pad in it
export function mount(el) {
  view = new EditorView({ parent: el, extensions: EditorView.cspNonce.of(nonce) })
  at = null
  return () => { keep(); view.destroy(); view = null; at = null }
}
const keep = () => { if (at && states.has(at)) Object.assign(states.get(at), { state: view.state, scroll: view.scrollDOM.scrollTop }) }

export function edit(id, kind) {
  if (!view) return
  const have = states.get(id)
  if (at === id && have?.kind === kind) return
  keep()
  for (const k of states.keys()) if (!(k in code)) states.delete(k)
  let s = states.get(id)
  if (!s || s.kind !== kind) states.set(id, (s = { kind, state: make(id, kind, s ? s.state.doc : code[id] || ''), scroll: 0 }))
  at = id
  view.setState(s.state)
  view.dispatch({ effects: wrap.reconfigure(S.settings.wrap ? EditorView.lineWrapping : []) })
  view.requestMeasure({ read: () => 0, write: () => { if (view) view.scrollDOM.scrollTop = s.scroll } })
  if (!S.over && matchMedia('(hover: hover)').matches) view.focus()
}

export const setWrap = (on) => view?.dispatch({ effects: wrap.reconfigure(on ? EditorView.lineWrapping : []) })
export const mark = (line) => view?.dispatch({ effects: markLine.of(line || 0) })
export const focus = () => view?.focus()
export function goTo(line, col = 1) {
  if (!view) return
  const l = view.state.doc.line(Math.max(1, Math.min(line, view.state.doc.lines)))
  view.dispatch({ selection: { anchor: Math.min(l.from + Math.max(0, col - 1), l.to) }, effects: EditorView.scrollIntoView(l.from, { y: 'center' }) })
  view.focus()
}
// replace puts other code in the pad on show, in one step of undo
export const replace = (text) => { view?.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text }, selection: { anchor: 0 } }); view?.focus() }
