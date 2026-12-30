import { EditorState, Extension, StateField } from '@codemirror/state'
import { Tooltip, TooltipView, showTooltip } from '@codemirror/view'
import { CompletionSymbol, getCompletionIndex, resolveMembers } from './symbols'

export interface SignatureInfo {
  label: string
  signature: string
  params: string[]
}

export interface SigState {
  pos: number
  activeParam: number
  sigs: SignatureInfo[]
  // Identity key used to avoid recreating the tooltip when nothing changed.
  key: string
}

interface Frame {
  kind: '(' | '[' | '{'
  openPos: number
  commas: number
}

interface ScanResult {
  stack: Frame[]
  // True when the cursor sits inside an unterminated string literal or
  // block comment, in which case signature help should be suppressed.
  suppressed: boolean
}

function scanFrames(text: string): ScanResult {
  const stack: Frame[] = []
  const n = text.length
  let i = 0
  let suppressed = false
  while (i < n) {
    const ch = text[i]
    const next = text[i + 1]
    if (ch === '/' && next === '/') {
      const nl = text.indexOf('\n', i + 2)
      if (nl < 0) {
        suppressed = true
        break
      }
      i = nl + 1
      continue
    }
    if (ch === '/' && next === '*') {
      const end = text.indexOf('*/', i + 2)
      if (end < 0) {
        suppressed = true
        break
      }
      i = end + 2
      continue
    }
    if (ch === '"' || ch === "'") {
      const quote = ch
      i++
      let closed = false
      while (i < n) {
        if (text[i] === '\\') {
          i += 2
          continue
        }
        if (text[i] === quote) {
          i++
          closed = true
          break
        }
        i++
      }
      if (!closed) {
        suppressed = true
        break
      }
      continue
    }
    if (ch === '(' || ch === '[' || ch === '{') {
      stack.push({ kind: ch, openPos: i, commas: 0 })
      i++
      continue
    }
    if (ch === ')' || ch === ']' || ch === '}') {
      const match = ch === ')' ? '(' : ch === ']' ? '[' : '{'
      for (let k = stack.length - 1; k >= 0; k--) {
        if (stack[k].kind === match) {
          stack.length = k
          break
        }
      }
      i++
      continue
    }
    if (ch === ',' && stack.length > 0 && stack[stack.length - 1].kind === '(') {
      stack[stack.length - 1].commas++
    }
    i++
  }
  return { stack, suppressed }
}

const ACCESS_RE = /([A-Za-z_]\w*)\s*(?:\.|->|::)\s*$/
const CALLEE_RE = /([A-Za-z_]\w*)\s*$/

// computeSignature inspects the text before `pos` and, when the cursor is
// inside the argument list of a known library/core function, returns the
// candidate signatures and the index of the active parameter.
export function computeSignature(state: EditorState, pos: number): SigState | null {
  const text = state.sliceDoc(0, pos)
  const { stack, suppressed } = scanFrames(text)
  if (suppressed) return null

  let frame: Frame | null = null
  for (let k = stack.length - 1; k >= 0; k--) {
    if (stack[k].kind === '(') {
      frame = stack[k]
      break
    }
  }
  if (!frame) return null

  const head = text.slice(Math.max(0, frame.openPos - 400), frame.openPos)
  const nameMatch = CALLEE_RE.exec(head)
  if (!nameMatch) return null
  const callee = nameMatch[1]
  const beforeName = head.slice(0, nameMatch.index)
  const accessMatch = ACCESS_RE.exec(beforeName)
  const accessTarget = accessMatch ? accessMatch[1] : null

  const idx = getCompletionIndex()
  let candidates: CompletionSymbol[]
  if (accessTarget) {
    candidates = resolveMembers(accessTarget, idx).filter(
      (m) => m.label === callee && (m.kind === 'method' || m.kind === 'function'),
    )
  } else {
    candidates = idx.symbols.filter((s) => s.label === callee && s.kind === 'function')
    const ctors = (idx.members[callee] || []).filter(
      (m) => m.label === callee && m.kind === 'method',
    )
    if (ctors.length) candidates = candidates.concat(ctors)
  }

  const sigs: SignatureInfo[] = []
  const seen = new Set<string>()
  for (const c of candidates) {
    if (!c.params) continue
    const prefix = c.detail ? c.detail.replace(/\([\s\S]*$/, '') : callee
    const signature = `${prefix}(${c.params.join(', ')})`
    if (seen.has(signature)) continue
    seen.add(signature)
    sigs.push({ label: c.label, signature, params: c.params })
  }
  if (!sigs.length) return null

  const activeParam = frame.commas
  const key = `${frame.openPos}:${activeParam}:${sigs.map((s) => s.signature).join('|')}`
  return { pos: frame.openPos, activeParam, sigs, key }
}

function createSigTooltip(sig: SigState): TooltipView {
  const dom = document.createElement('div')
  dom.className = 'cm-sig-tooltip'
  for (const s of sig.sigs) {
    const row = document.createElement('div')
    row.className = 'cm-sig-row'
    const openIdx = s.signature.indexOf('(')
    row.appendChild(document.createTextNode(openIdx >= 0 ? s.signature.slice(0, openIdx + 1) : `${s.signature}(`))
    s.params.forEach((p, i) => {
      if (i > 0) row.appendChild(document.createTextNode(', '))
      const span = document.createElement('span')
      span.textContent = p
      if (i === sig.activeParam) span.className = 'cm-sig-active'
      row.appendChild(span)
    })
    row.appendChild(document.createTextNode(')'))
    dom.appendChild(row)
  }
  return { dom }
}

const sigField = StateField.define<SigState | null>({
  create(state) {
    return computeSignature(state, state.selection.main.head)
  },
  update(value, tr) {
    if (!tr.docChanged && !tr.selection) return value
    const next = computeSignature(tr.state, tr.state.selection.main.head)
    if (value && next && value.key === next.key) return value
    return next
  },
})

const sigTooltip = showTooltip.compute([sigField], (state) => {
  const v = state.field(sigField)
  if (!v) return null
  const tooltip: Tooltip = {
    pos: v.pos,
    above: false,
    arrow: false,
    create: () => createSigTooltip(v),
  }
  return tooltip
})

// signatureHelp returns the extension that shows parameter signatures while
// typing a call to a known library/core function.
export function signatureHelp(): Extension {
  return [sigField, sigTooltip]
}
