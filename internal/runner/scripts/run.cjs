// Runs a Tinkpad pad: node run.cjs <pad> <mark> <project folder>
'use strict'
const fs = require('node:fs')
const path = require('node:path')
const nodeModule = require('node:module')
const inspector = require('node:inspector')
const { pathToFileURL, fileURLToPath } = require('node:url')

const [, , file, mark, project] = process.argv
const root = project || process.cwd()
const padPath = path.join(root, 'pad.js')
const padURL = pathToFileURL(padPath).href
const here = pathToFileURL(__filename).href
process.argv = [process.argv[0], padPath]

const stdout = process.stdout, write = stdout.write, stringify = JSON.stringify
const send = (report) => write.call(stdout, '\x1eTP' + mark + stringify(report) + '\n')

// ---------- values ----------

const DEEP = 6, WIDE = 100, LONG = 20000
let left = 0

const text = (s, k, c) => ({ k, v: s.slice(0, LONG), ...(s.length > LONG && { m: true }), ...(c && { c }) })
const nameOf = (v) => { try { const p = Object.getPrototypeOf(v); return p === null ? '' : (Object.prototype.hasOwnProperty.call(p, 'constructor') && p.constructor?.name) || Object.getPrototypeOf(p)?.constructor?.name || 'Object' } catch { return 'Object' } }

function items(node, pairs, size, deep, above) {
  node.n = size
  node.i = []
  if (deep >= DEEP) return size ? { ...node, m: true } : node
  for (const [key, value, own] of pairs) {
    if (node.i.length >= WIDE || left <= 0) { node.m = true; break }
    node.i.push([key, own || describe(value, deep + 1, above)])
  }
  return node
}

function* fields(v) {
  for (const key of Reflect.ownKeys(v)) {
    const d = Reflect.getOwnPropertyDescriptor(v, key)
    if (!d || !d.enumerable) continue
    const name = typeof key === 'symbol' ? `[${key.toString()}]` : key
    yield 'value' in d ? [name, d.value] : [name, null, { k: 'cut', v: 'a getter, not run' }]
  }
}

function describe(v, deep = 0, above = []) {
  left--
  switch (typeof v) {
    case 'undefined': return { k: 'nil', v: 'undefined' }
    case 'boolean': return { k: 'bool', v: String(v) }
    case 'number': return { k: 'num', v: Object.is(v, -0) ? '-0' : String(v) }
    case 'bigint': return text(v + 'n', 'num')
    case 'string': return text(v, 'str')
    case 'symbol': return text(v.toString(), 'obj')
    case 'function': return { k: 'func', v: (/^class\b/.test(Function.prototype.toString.call(v)) ? 'class ' : 'function ') + (v.name || '(no name)') }
  }
  if (v === null) return { k: 'nil', v: 'null' }
  const c = nameOf(v)
  if (above.includes(v)) return { k: 'cut', v: `the same ${c || 'object'} again` }
  above = [...above, v]
  try {
    if (Array.isArray(v)) return items({ k: 'list', ...(c !== 'Array' && { c }) }, v.entries(), v.length, deep, above)
    if (v instanceof Date) return { k: 'obj', c, v: isNaN(v) ? 'Invalid Date' : v.toISOString() }
    if (v instanceof RegExp) return text(String(v), 'obj', c)
    if (v instanceof Error) return text(v.message, 'obj', v.name || c)
    if (v instanceof Map) return items({ k: 'map', c }, [...v].map(([k, x]) => [typeof k === 'string' ? k : brief(k), x]), v.size, deep, above)
    if (v instanceof Set) return items({ k: 'list', c }, [...v].entries(), v.size, deep, above)
    if (v instanceof Promise) return { k: 'obj', c, v: 'not awaited' }
    if (ArrayBuffer.isView(v) && !(v instanceof DataView)) return items({ k: 'list', c }, v.entries(), v.length, deep, above)
    if (v instanceof URL || v instanceof URLSearchParams) return text(String(v), 'obj', c)
    if (typeof Response !== 'undefined' && v instanceof Response) return items({ k: 'obj', c }, Object.entries({ status: v.status, statusText: v.statusText, url: v.url, headers: Object.fromEntries(v.headers) }), 4, deep, above)
    if (v instanceof Number || v instanceof String || v instanceof Boolean) return text(String(v), 'obj', c)
    const all = [...fields(v)]
    return items({ k: c === 'Object' || c === '' ? 'map' : 'obj', ...(c !== 'Object' && c && { c }) }, all, all.length, deep, above)
  } catch (e) {
    return { k: 'obj', c, v: "can't be shown: " + (e?.message ?? e) }
  }
}
const brief = (k) => { const d = describe(k, DEEP); return d.v ?? `${d.c || (d.k === 'list' ? 'Array' : 'Object')}(${d.n})` }

const value = (v, label) => { left = 5000; send({ t: 'value', value: describe(v), ...(label && { label }) }) }

// ---------- errors ----------

let shift = 0 // columns the first line was moved by

function trace(stack) {
  const out = []
  for (const line of String(stack).split('\n')) {
    const m = line.match(/^\s+at (?:(.*?) \()?(.*?):(\d+):(\d+)\)?$/)
    if (!m || m[2] === __filename || m[2] === here || /^node:/.test(m[2])) continue
    const pad = m[2] === padURL || m[2] === padPath
    let at = m[2]
    try { if (at.startsWith('file:')) at = fileURLToPath(at) } catch {}
    const n = +m[3], col = +m[4]
    out.push({ file: pad ? 'pad.js' : at, line: n, ...(pad && { col: Math.max(1, n === 1 ? col - shift : col) }), fn: /^(async )?<anonymous>$|^eval$/.test(m[1] || '') ? '' : m[1] || '', pad })
  }
  return out
}

function error(e, at) {
  if (!(e instanceof Error) && !(e && typeof e === 'object' && 'stack' in e && 'message' in e)) {
    left = 1000
    return send({ t: 'error', type: 'Thrown', message: typeof e === 'string' ? e : '', value: typeof e === 'string' ? undefined : describe(e), trace: at ? [at] : [] })
  }
  let frames = trace(e.stack)
  if (!at && lines.has(e)) at = { file: 'pad.js', line: lines.get(e), fn: '', pad: true }
  if (at && !frames.some((f) => f.pad)) frames = [at, ...frames]
  const cause = e.cause === undefined ? undefined : e.cause instanceof Error ? `${e.cause.name}: ${e.cause.message}` : brief(e.cause)
  send({ t: 'error', type: String(e.name || nameOf(e)), message: String(e.message).slice(0, LONG), trace: frames.slice(0, 60), ...(cause && { cause }), ...(e.errors?.length && { value: describe([...e.errors]) }) })
}

process.on('uncaughtException', (e) => { error(e); process.exit(1) })

// ---------- imports ----------

// A pad is run piece by piece like in a REPL, where `import … from` isn't
// allowed and import() looks beside this file. Both are pointed at the
// project, on the lines they were on.

let hooked = false
const fromPad = (context) => (context.parentURL === here ? { ...context, parentURL: padURL } : context)
if (nodeModule.registerHooks) {
  nodeModule.registerHooks({ resolve: (s, context, next) => next(s, fromPad(context)) })
  hooked = true
} else if (nodeModule.register) {
  const hook = `export const resolve = (s, c, next) => next(s, c.parentURL === ${stringify(here)} ? { ...c, parentURL: ${stringify(padURL)} } : c)`
  nodeModule.register('data:text/javascript,' + encodeURIComponent(hook))
  hooked = true
}
const padRequire = nodeModule.createRequire(padPath)

function find(spec) {
  spec = String(spec)
  if (/^\.{0,2}\//.test(spec)) return new URL(spec, padURL).href
  if (/^[a-z][a-z\d+.-]+:/i.test(spec)) return spec
  if (path.isAbsolute(spec)) return pathToFileURL(spec).href
  if (hooked || nodeModule.builtinModules.includes(spec)) return spec
  return pathToFileURL(padRequire.resolve(spec)).href
}

const load = (spec, options) => { spec = find(spec); return options ? import(spec, options) : import(spec) }

// need is a static import. Its errors have no line of their own, so they get one.
const lines = new WeakMap()
async function need(line, spec, names, options) {
  try {
    const m = await load(spec, options)
    for (const n of names) if (!(n in m)) throw new SyntaxError(`The module '${spec}' has no export named '${n}'`)
    return m
  } catch (e) {
    if (e instanceof Error) lines.set(e, line)
    throw e
  }
}

// words finds the pieces of code outside strings, comments and regular
// expressions, and calls at(word, index) for import and export
function* keywords(code) {
  const stack = [] // open braces; true for one that ends a ${…}
  let before = '', i = 0 // the last thing that matters
  const string = (q) => { for (i++; i < code.length && code[i] !== q && code[i] !== '\n'; i++) if (code[i] === '\\') i++; i++ }
  const template = () => {
    for (; i < code.length; i++) {
      if (code[i] === '\\') i++
      else if (code[i] === '`') return void i++
      else if (code[i] === '$' && code[i + 1] === '{') { i += 2; stack.push(true); return }
    }
  }
  let fresh = true // at the start of a statement
  while (i < code.length) {
    const c = code[i]
    if (/\s/.test(c)) { if (c === '\n' && !/[,(=[{:?&|+\-*/<>.]$/.test(before)) fresh = true; i++; continue }
    if (c === '/' && code[i + 1] === '/') { while (i < code.length && code[i] !== '\n') i++; continue }
    if (c === '/' && code[i + 1] === '*') { const e = code.indexOf('*/', i + 2); i = e < 0 ? code.length : e + 2; continue }
    if (c === "'" || c === '"') { string(c); before = 'x'; fresh = false; continue }
    if (c === '`') { i++; template(); before = 'x'; fresh = false; continue }
    if (c === '/' && (/[(,=:[!&|?{};+\-*%~^<>]$/.test(before) || before === '' || /^(return|typeof|case|in|of|delete|void|throw|new|await|yield)$/.test(before))) {
      let set = false
      for (i++; i < code.length && (set || code[i] !== '/') && code[i] !== '\n'; i++) { if (code[i] === '\\') i++; else if (code[i] === '[') set = true; else if (code[i] === ']') set = false }
      i++; before = 'x'; fresh = false; continue
    }
    const word = /[\p{ID_Start}$_]/u.test(c) ? code.slice(i).match(/^[\p{ID_Continue}$]+/u)[0] : ''
    if (word) {
      if ((word === 'import' || word === 'export') && before !== '.') {
        const skip = yield { word, at: i, fresh: fresh && !stack.length }
        if (skip) { i = skip; before = ';'; fresh = true; continue }
      }
      i += word.length; before = word; fresh = false; continue
    }
    if (c === '{') stack.push(false)
    if (c === '}' && stack.pop()) { i++; template(); before = 'x'; fresh = false; continue }
    i++; before = c; fresh = c === ';' || c === '}'
  }
}

const STATIC = /^import\s*(?:(type\s+(?!from\b|,))?([\p{ID_Start}$_*{][^'"`;()]*?)\s*from\s*)?(['"])([^'"\n]+)\3(?:\s*(?:with|assert)\s*(\{[^}]*\}))?[ \t]*;?/u
const EXPORT = /^export\s+(default\s+|(?=(?:async\s+function|const|let|var|function|class)\b))/

function rewrite(code) {
  let out = '', from = 0
  const put = (at, end, s) => { out += code.slice(from, at) + s; from = end }
  const it = keywords(code)
  for (let r = it.next(), end; !r.done; r = it.next(end)) {
    const { word, at, fresh } = r.value
    const rest = code.slice(at)
    end = undefined
    if (word === 'export') {
      const m = fresh && rest.match(EXPORT)
      if (m) put(at, at + m[0].length, m[0].replace(/[^\n]/g, ' '))
      continue
    }
    if (/^import\s*\(/.test(rest)) { put(at, at + 6, '__tinkpad.load'); continue }
    if (/^import\s*\.\s*meta\b/.test(rest)) { put(at, at + rest.match(/^import\s*\.\s*meta/)[0].length, '__tinkpad.meta'); continue }
    const m = fresh && rest.match(STATIC)
    if (!m) continue
    const js = binding(code.slice(0, at).split('\n').length, m[1], m[2], stringify(m[4]), m[5])
    end = at + m[0].length
    put(at, end, js + '\n'.repeat(m[0].split('\n').length - 1))
  }
  return out + code.slice(from)
}

function binding(line, type, names, spec, options) {
  const opts = options ? `, { with: ${options.replace(/\s+/g, ' ')} }` : ''
  if (type) return ';'
  if (!names) return `await __tinkpad.need(${line}, ${spec}, []${opts});`
  names = names.replace(/\/\*[\s\S]*?\*\/|\/\/[^\n]*/g, ' ')
  const need = [], parts = []
  let all = ''
  const braces = names.match(/\{([\s\S]*)\}/)
  for (const one of (braces?.[1] || '').split(',').map((s) => s.trim()).filter(Boolean)) {
    if (/^type\s+(?!as\b)/.test(one)) continue
    const [name, as] = one.split(/\s+as\s+/)
    need.push(name)
    parts.push(as ? `${name}: ${as}` : name)
  }
  for (const one of names.replace(/\{[\s\S]*\}/, '').split(',').map((s) => s.trim()).filter(Boolean)) {
    const star = one.match(/^\*\s*as\s+(\S+)$/)
    if (star) all = star[1]
    else { need.push('default'); parts.push(`default: ${one}`) }
  }
  const from = `await __tinkpad.need(${line}, ${spec}, ${stringify(need)}${opts})`
  if (all) return `const ${all} = ${from}${parts.length ? `, { ${parts.join(', ')} } = ${all}` : ''};`
  return `const { ${parts.join(', ')} } = ${from};`
}

// ---------- running ----------

const session = new inspector.Session()
session.connect()
const post = (method, params) => new Promise((ok, no) => session.post(method, params, (e, r) => (e ? no(Object.assign(new Error(e.message), { inspector: true })) : ok(r))))

let taken
const tools = { load, need, meta: { url: padURL, filename: padPath, dirname: root, resolve: (s) => find(s) }, take: (v) => { taken = v }, on: false }
const hide = (name, v) => Object.defineProperty(globalThis, name, { value: v, writable: true, configurable: true, enumerable: false })
hide('__tinkpad', tools)
hide('require', padRequire)
hide('module', { exports: {}, id: padPath, filename: padPath, paths: [] })
hide('exports', globalThis.module.exports)
hide('__filename', padPath)
hide('__dirname', root)

// real turns the debugger's description of a value into the value itself
async function real(o) {
  if (!('objectId' in o)) return 'unserializableValue' in o ? (o.type === 'bigint' ? BigInt(o.unserializableValue.slice(0, -1)) : Number(o.unserializableValue)) : o.value
  const self = (await post('Runtime.evaluate', { expression: 'globalThis' })).result
  await post('Runtime.callFunctionOn', { objectId: self.objectId, functionDeclaration: 'function (v) { __tinkpad.take(v) }', arguments: [{ objectId: o.objectId }] })
  return taken
}

const before = '__tinkpad.on = true; void 0; '

async function evaluate(code) {
  tools.on = false
  const lead = /^\s*(['"])use strict\1/.test(code) ? `'use strict'; ${before}` : before
  shift = lead.length
  const r = await post('Runtime.evaluate', { expression: `${lead}${code}\n//# sourceURL=${padURL}`, replMode: true, awaitPromise: true })
  return { ...r, began: tools.on }
}

// plain turns TypeScript into JavaScript, in Node versions that can
function plain(code) {
  if (!nodeModule.stripTypeScriptTypes) return null
  const say = process.emitWarning
  process.emitWarning = () => {}
  try { return nodeModule.stripTypeScriptTypes(code) } catch { return null } finally { process.emitWarning = say }
}

async function main() {
  const code = fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '').replace(/^#!/, '//')
  // Code that doesn't compile hasn't begun, so it is safe to try it another way
  let r = await evaluate(rewrite(code))
  if (r.exceptionDetails && !r.began) {
    const js = plain(code)
    if (js !== null && js !== code) {
      const again = await evaluate(rewrite(js))
      if (!again.exceptionDetails || again.began) r = again
    }
  }
  const bad = r.exceptionDetails
  if (bad) {
    // Code that ends too soon fails on a line Tinkpad added
    const all = code.split('\n'), past = bad.lineNumber >= all.length
    const line = past ? all.length : bad.lineNumber + 1, col = past ? all[all.length - 1].length + 1 : bad.columnNumber + 1
    const at = r.began ? null : { file: 'pad.js', line, col: Math.max(1, line === 1 && !past ? col - shift : col), fn: '', pad: true }
    error(await real(bad.exception), at)
    process.exitCode = 1
    session.disconnect()
    return process.exit(1)
  }
  let v = await real(r.result), label
  if (v instanceof Promise) [v, label] = [await v, 'awaited']
  session.disconnect()
  if (v === undefined || /^(Timeout|Immediate)$/.test(v === null || typeof v !== 'object' ? '' : nameOf(v))) return // what setTimeout gives back is no answer
  value(v, label)
}

main().catch((e) => { error(e); process.exit(1) })
