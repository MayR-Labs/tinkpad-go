// Tries a pattern the way of JavaScript, away from the page: one that never
// ends would freeze it, and a worker can be stopped.
const MOST = 1000

// names gives each group's name by its number, which JavaScript doesn't tell
function names(source) {
  const out = ['']
  for (let i = 0, set = false; i < source.length; i++) {
    const c = source[i]
    if (c === '\\') i++
    else if (c === '[') set = true
    else if (c === ']') set = false
    else if (c === '(' && !set) {
      if (source[i + 1] !== '?') out.push('')
      else { const m = source.slice(i).match(/^\(\?<([^=!>][^>]*)>/); if (m) out.push(m[1]) }
    }
  }
  return out
}

onmessage = ({ data: { pattern, flags, text, replace } }) => {
  const out = { matches: [], ms: 0 }
  try {
    const re = new RegExp(pattern, flags.includes('d') ? flags : flags + 'd'), called = names(pattern), began = performance.now()
    const take = (m) => out.matches.push(m.indices.map((at, i) => ({ name: called[i] || '', from: at ? at[0] : -1, to: at ? at[1] : -1 })))
    if (re.global) {
      for (const m of text.matchAll(re)) {
        if (out.matches.length === MOST) { out.more = true; break }
        take(m)
      }
    } else {
      const m = re.exec(text)
      if (m) take(m)
    }
    out.ms = Math.round((performance.now() - began) * 1000) / 1000
    if (replace !== null) out.replaced = text.replace(new RegExp(pattern, flags), replace)
  } catch (e) {
    out.error = e.message.replace(/^Invalid regular expression: (\/[^]*\/\w*: )?/, '')
  }
  postMessage(out)
}
