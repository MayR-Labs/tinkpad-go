// A pattern of the playground as code for a pad of its language

const js = JSON.stringify
const single = (s) => "'" + s.replace(/[\\']/g, '\\$&') + "'"
const raw = (s) => (/["\n\r]|\\$/.test(s) ? js(s) : `r"${s}"`)

function php({ pattern, flags, text, replace }) {
  const mark = [...'/~#%!@'].find((c) => !pattern.includes(c))
  // One nobody writes, for a pattern that has all of them
  const p = mark ? single(mark + pattern + mark + flags) : `"\\x01" . ${single(pattern)} . "\\x01${flags}"`
  return `$text = ${single(text)};\n` + (replace !== null ? `preg_replace(${p}, ${single(replace)}, $text)` : `preg_match_all(${p}, $text, $matches, PREG_SET_ORDER);\n$matches`)
}

function python({ pattern, flags, text, replace }) {
  const f = [...flags].map((x) => 're.' + x.toUpperCase()).join(' | ')
  return `import re\n\ntext = ${js(text)}\n` + (replace !== null
    ? `re.sub(${raw(pattern)}, ${raw(replace)}, text${f && `, flags=${f}`})`
    : `[[m[0], *m.groups()] for m in re.finditer(${raw(pattern)}, text${f && `, ${f}`})]`)
}

function go({ pattern, flags, text, replace }) {
  const p = (flags ? `(?${flags})` : '') + pattern
  return `re := regexp.MustCompile(${/[`\r]/.test(p) ? js(p) : '`' + p + '`'})\ntext := ${js(text)}\n` + (replace !== null ? `re.ReplaceAllString(text, ${js(replace)})` : 're.FindAllStringSubmatch(text, -1)')
}

function javascript({ pattern, flags, text, replace }) {
  let p
  try { p = new RegExp(pattern, flags).toString() } catch { p = `new RegExp(${js(pattern)}, ${js(flags)})` }
  return `const re = ${p}\nconst text = ${js(text)}\n` + (replace !== null ? `text.replace(re, ${js(replace)})` : flags.includes('g') ? '[...text.matchAll(re)].map((m) => [...m])' : 're.exec(text)')
}

export const inCode = (r) => ({ php, python, go, javascript })[r.flavour](r)
