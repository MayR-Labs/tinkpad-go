// API client. The key of this run comes from a one-time code in the address
// and stays in this tab only.
const KEY = 'tinkpad-token'

export class ApiError extends Error {
  constructor(status, body) {
    super(body?.message || (status ? `HTTP ${status}` : 'Tinkpad isn’t answering'))
    this.status = status
    this.code = body?.error || (status ? 'failed' : 'offline')
  }
}

export const hasToken = () => !!sessionStorage.getItem(KEY)

// signIn trades the code in the address for the key. It returns the pad to show.
export async function signIn(hash = location.hash) {
  const m = hash.match(/^#code=([0-9a-f]+)(?:&pad=(\w+))?/)
  if (!m) return null
  if (location.hash) history.replaceState(null, '', location.pathname)
  try {
    sessionStorage.setItem(KEY, (await api('/session', { method: 'POST', body: { code: m[1] } })).token)
  } catch (e) {
    if (!hasToken()) throw e // else this tab has a key from before
  }
  return m[2] || null
}

const request = (path, init = {}) => fetch('/api' + path, { ...init, headers: { 'X-Tinkpad-Token': sessionStorage.getItem(KEY) || '', ...init.headers } })

export async function api(path, { method = 'GET', body, ...more } = {}) {
  let res
  try {
    res = await request(path, { method, ...more, ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }) })
  } catch {
    throw new ApiError(0)
  }
  if (res.status === 204) return null
  const answer = await res.json().catch(() => null)
  if (!res.ok) throw new ApiError(res.status, answer)
  return answer
}

export const post = (path, body = {}) => api(path, { method: 'POST', body })
export const put = (path, body, more) => api(path, { method: 'PUT', body, ...more })
export const del = (path) => api(path, { method: 'DELETE' })

// follow calls on() for each message until the stream ends
export async function follow(on) {
  let res
  try { res = await request('/follow') } catch { throw new ApiError(0) }
  if (!res.ok) throw new ApiError(res.status, await res.json().catch(() => null))
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  let rest = ''
  for (;;) {
    let chunk
    try { chunk = await reader.read() } catch { return }
    if (chunk.done) return
    const lines = (rest + chunk.value).split('\n')
    rest = lines.pop()
    for (const line of lines) if (line) on(JSON.parse(line))
  }
}
