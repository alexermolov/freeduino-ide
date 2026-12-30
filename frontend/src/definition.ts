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

// findLocalDefinition searches the current document for a declaration of
// `word`, ignoring the occurrence at cursorPos (which is likely a usage).
function findLocalDefinition(state: EditorState, word: string, cursorPos: number): number | null {
  const text = state.doc.toString()
  const esc = word.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const patterns = [
    new RegExp(`#[ \\t]*define[ \\t]+${esc}\\b`),
    new RegExp(`\\b(?:class|struct|enum)\\s+${esc}\\b`),
    new RegExp(`\\b[A-Za-z_][\\w:<>,*&\\s]*\\s+${esc}\\s*\\(`),
  ]
  for (const re of patterns) {
    const m = re.exec(text)
    if (!m) continue
    const idxInMatch = m[0].lastIndexOf(word)
    const off = m.index + (idxInMatch >= 0 ? idxInMatch : 0)
    if (off !== cursorPos) return off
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
