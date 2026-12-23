import { useRef, useState } from 'preact/hooks'
import { html, cx } from './lib.js'
import { S } from './state.js'

// Split has a divider that can be dragged, or moved with the arrow keys
export function Split({ children }) {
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
