// Shared C++ lexing helpers and patterns used by the editor language features
// (autocompletion, signature help and go-to-definition).

import { EditorState } from '@codemirror/state'

// WORD_RE matches an identifier starting at the current position.
export const WORD_RE = /[A-Za-z_]\w*/
// IDENT_RE matches a complete identifier.
export const IDENT_RE = /^[A-Za-z_]\w*$/
export const IDENT_CHAR_RE = /[A-Za-z0-9_]/

// ACCESS_RE matches a member-access prefix ending in `.`, `->` or `::`,
// capturing the identifier before it.
export const ACCESS_RE = /([A-Za-z_]\w*)\s*(?:\.|->|::)\s*$/

// ACCESS_LOOKBEHIND bounds how far before the cursor we scan for a member
// access target.
export const ACCESS_LOOKBEHIND = 300

// matchAccessTarget returns the object/namespace identifier that precedes a
// trailing `.`, `->` or `::` in `text`, if any.
export function matchAccessTarget(text: string): string | null {
  const m = ACCESS_RE.exec(text)
  return m ? m[1] : null
}

// accessTargetBefore returns the member-access target directly before `pos`.
export function accessTargetBefore(state: EditorState, pos: number): string | null {
  const from = Math.max(0, pos - ACCESS_LOOKBEHIND)
  return matchAccessTarget(state.sliceDoc(from, pos))
}

// startsWithCI checks a case-insensitive prefix; `prefix` must be lowercase.
export function startsWithCI(label: string, prefix: string): boolean {
  return label.length >= prefix.length && label.slice(0, prefix.length).toLowerCase() === prefix
}

export function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}
