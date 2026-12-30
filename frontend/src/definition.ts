import { EditorState, Extension } from '@codemirror/state'
import { EditorView, keymap } from '@codemirror/view'
import { CompletionSymbol, getCompletionIndex, resolveMembers } from './symbols'

export interface DefinitionTarget {
  file?: string
  line?: number
  name: string
}

interface WordRange {
  word: string
  from: number
  to: number
}

function identifierAt(state: EditorState, pos: number): WordRange | null {
  const line = state.doc.lineAt(pos)
  const text = line.text
  const offset = pos - line.from
  let s = offset
  let e = offset
  while (s > 0 && /[A-Za-z0-9_]/.test(text[s - 1])) s--
  while (e < text.length && /[A-Za-z0-9_]/.test(text[e])) e++
  if (e === s) return null
  if (/[0-9]/.test(text[s])) return null
  return { word: text.slice(s, e), from: line.from + s, to: line.from + e }
}

const ACCESS_RE = /([A-Za-z_]\w*)\s*(?:\.|->|::)\s*$/

// resolveDefinition resolves the identifier at `pos` to its definition in the
// library/core index, falling back to a declaration in the current document.
export function resolveDefinition(state: EditorState, pos: number): DefinitionTarget | null {
  const id = identifierAt(state, pos)
  if (!id) return null
  const idx = getCompletionIndex()
  const before = state.sliceDoc(Math.max(0, id.from - 300), id.from)
  const access = ACCESS_RE.exec(before)

  let candidates: CompletionSymbol[] = []
  if (access) {
    candidates = resolveMembers(access[1], idx).filter((m) => m.label === id.word)
  }
  if (!candidates.length) {
    candidates = idx.symbols.filter((s) => s.label === id.word)
  }
  const located = candidates.find((c) => c.file && c.line)
  if (located) {
    return { file: located.file, line: located.line, name: located.label }
  }

  const local = findLocalDefinition(state, id.word, id.from)
  if (local != null) {
    return { line: state.doc.lineAt(local).number, name: id.word }
  }
  return null
}

// Keywords that can precede an identifier at a call site but never act as a
// declaration's type, so they must not be mistaken for a definition.
const NON_TYPE_TOKENS = new Set([
  'return', 'if', 'else', 'for', 'while', 'do', 'switch', 'case', 'default',
  'goto', 'throw', 'new', 'delete', 'sizeof', 'operator', 'typedef', 'using',
  'namespace', 'public', 'private', 'protected', 'co_return',
])

function firstNonSpaceChar(s: string): string {
  for (let i = 0; i < s.length; i++) {
    if (!/\s/.test(s[i])) return s[i]
  }
  return ''
}

function lastTokenInfo(s: string): { tok: string; start: number } | null {
  let end = s.length
  while (end > 0 && /\s/.test(s[end - 1])) end--
  if (end === 0) return null
  if (end >= 2 && s[end - 1] === '>' && s[end - 2] === '-') {
    return { tok: '->', start: end - 2 }
  }
  let start = end
  if (/[A-Za-z0-9_]/.test(s[end - 1])) {
    while (start > 0 && /[A-Za-z0-9_]/.test(s[start - 1])) start--
  } else if (s[end - 1] === ':') {
    start = end - 1
    if (start > 0 && s[start - 1] === ':') start--
  } else {
    start = end - 1
  }
  return { tok: s.slice(start, end), start }
}

const IDENT_RE = /^[A-Za-z_]\w*$/

// isLocalDeclaration decides whether the identifier `word` occurring at `off`
// is a declaration/definition rather than a use (a call, a member access, etc.).
function isLocalDeclaration(text: string, off: number, word: string): boolean {
  const before = text.slice(0, off)
  const after = text.slice(off + word.length)

  // #define WORD
  if (/(?:^|\n)[ \t]*#[ \t]*define[ \t]+$/.test(before)) return true
  // class/struct/enum/union TYPE
  if (/\b(?:class|struct|enum|union)\s+$/.test(before)) return true

  const trimmedBefore = before.replace(/\s+$/, '')
  // a.b / a->b / destructor ~T: never a plain declaration
  if (trimmedBefore.endsWith('.') || trimmedBefore.endsWith('->') || trimmedBefore.endsWith('~')) {
    return false
  }

  // The character after the name must begin a declarator or initializer.
  const nextCh = firstNonSpaceChar(after)
  if (!nextCh || !'(=[;,){'.includes(nextCh)) return false

  // Out-of-line definition `Ret Class::name`: strip the qualifier chain and
  // require a real type token before it. A bare `Ns::name(` is a call.
  if (trimmedBefore.endsWith('::')) {
    const stripped = trimmedBefore.replace(/(?:[A-Za-z_]\w*\s*::\s*)+$/, '')
    const q = lastTokenInfo(stripped)
    return !!q && IDENT_RE.test(q.tok) && !NON_TYPE_TOKENS.has(q.tok)
  }

  const info = lastTokenInfo(trimmedBefore)
  if (!info) return false
  const { tok } = info
  if (tok === '*' || tok === '&' || tok === '>') {
    // Pointer/reference/template return type: require a type token before it.
    const prior = lastTokenInfo(trimmedBefore.slice(0, info.start))
    if (!prior) return false
    return (
      (IDENT_RE.test(prior.tok) && !NON_TYPE_TOKENS.has(prior.tok)) ||
      prior.tok === '*' ||
      prior.tok === '&' ||
      prior.tok === '>'
    )
  }
  if (IDENT_RE.test(tok)) return !NON_TYPE_TOKENS.has(tok)
  return false
}

// findLocalDefinition searches the current document for a declaration of
// `word`, ignoring the occurrence at cursorPos (which is likely a usage).
function findLocalDefinition(state: EditorState, word: string, cursorPos: number): number | null {
  const text = state.doc.toString()
  const esc = word.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const re = new RegExp(`\\b${esc}\\b`, 'g')
  let m: RegExpExecArray | null
  while ((m = re.exec(text))) {
    const off = m.index
    if (off === cursorPos) continue
    if (isLocalDeclaration(text, off, word)) return off
  }
  return null
}

// goToDefinitionExtension wires Ctrl/Cmd+click and F12 to `onNavigate`.
export function goToDefinitionExtension(
  onNavigate: (target: DefinitionTarget) => void,
): Extension {
  const trigger = (view: EditorView, pos: number): boolean => {
    const target = resolveDefinition(view.state, pos)
    if (!target) return false
    onNavigate(target)
    return true
  }
  return [
    EditorView.domEventHandlers({
      mousedown(event, view) {
        if (!(event.ctrlKey || event.metaKey) || event.button !== 0) return false
        const pos = view.posAtCoords({ x: event.clientX, y: event.clientY })
        if (pos == null) return false
        if (trigger(view, pos)) {
          event.preventDefault()
          return true
        }
        return false
      },
    }),
    keymap.of([
      {
        key: 'F12',
        run: (view) => trigger(view, view.state.selection.main.head),
      },
    ]),
  ]
}
