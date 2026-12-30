import { Completion, CompletionContext, CompletionResult } from '@codemirror/autocomplete'
import { WORD_RE, accessTargetBefore, startsWithCI } from './cpp'
import { ARDUINO_CONSTS, CPP_KEYWORDS } from './keywords'
import { CompletionIndex, CompletionSymbol, getCompletionIndex, resolveMembers } from './symbols'
import { useStore } from '../store'

const INCLUDE_RE = /^\s*#\s*include\s*([<"])([^\s<>"]*)$/
const MAX_OPTIONS = 400

// A branch either does not apply (`undefined`), applies but yields no options
// (`null`), or produces a completion result.
type BranchResult = CompletionResult | null | undefined

function kindToType(kind: string): string {
  switch (kind) {
    case 'class':
    case 'struct':
      return 'class'
    case 'function':
    case 'method':
      return 'function'
    case 'constant':
      return 'constant'
    case 'type':
      return 'type'
    case 'variable':
    case 'field':
      return 'variable'
    default:
      return 'text'
  }
}

function toCompletion(s: CompletionSymbol): Completion {
  return { label: s.label, detail: s.detail || undefined, type: kindToType(s.kind) }
}

// collectCompletions merges completion groups, de-duplicating by label and
// applying a case-insensitive prefix filter.
function collectCompletions(groups: Completion[][], prefixLower: string): Completion[] {
  const seen = new Set<string>()
  const out: Completion[] = []
  for (const group of groups) {
    for (const c of group) {
      if (out.length >= MAX_OPTIONS) return out
      if (!c.label || seen.has(c.label)) continue
      if (prefixLower && !startsWithCI(c.label, prefixLower)) continue
      seen.add(c.label)
      out.push(c)
    }
  }
  return out
}

// buildOptions converts symbols into completion options, de-duplicating by
// label and applying a case-insensitive prefix filter.
function buildOptions(symbols: CompletionSymbol[], prefixLower: string): Completion[] {
  return collectCompletions([symbols.map(toCompletion)], prefixLower)
}

// localSketchHeaders returns workspace-relative header paths from the open
// sketch (e.g. "MyLib.h", "sub/helper.h") for `#include` completion.
function localSketchHeaders(): string[] {
  const sketch = useStore.getState().activeSketch
  if (!sketch) return []
  const seen = new Set<string>()
  for (const f of sketch.files) {
    const ext = (f.ext || '').toLowerCase()
    if (ext !== 'h' && ext !== 'hpp' && ext !== 'hh') continue
    // Paths are relative to the workspace: "<sketch>/rel/path.h".
    const rel = f.path.split('/').slice(1).join('/')
    if (rel) seen.add(rel)
  }
  return [...seen]
}

// completeInclude suggests header names for `#include <...>` / `#include "..."`
// from the installed libraries and cores as well as the open sketch.
function completeInclude(context: CompletionContext, idx: CompletionIndex): BranchResult {
  const lineStart = context.state.doc.lineAt(context.pos).from
  const lineBefore = context.state.sliceDoc(lineStart, context.pos)
  const inc = INCLUDE_RE.exec(lineBefore)
  if (!inc) return undefined

  const prefix = inc[2]
  if (!prefix && !context.explicit) return null

  const from = context.pos - prefix.length
  const local = localSketchHeaders()
  const localSet = new Set(local)
  const library = idx.headers.filter((h) => !localSet.has(h))
  // Quoted includes prefer local sketch headers; angle includes prefer
  // installed libraries.
  const ordered = inc[1] === '"' ? [...local, ...library] : [...library, ...local]
  const options = buildOptions(
    ordered.map((h) => ({ label: h, kind: 'header' })),
    prefix.toLowerCase(),
  )
  return options.length ? { from, options } : null
}

// completeMemberAccess suggests members after `obj.`, `obj->` and `ns::`.
function completeMemberAccess(
  context: CompletionContext,
  idx: CompletionIndex,
  from: number,
  prefixLower: string,
): BranchResult {
  const target = accessTargetBefore(context.state, from)
  if (!target) return undefined
  const options = buildOptions(resolveMembers(target, idx), prefixLower)
  return options.length ? { from, options } : null
}

// completeGlobal merges indexed symbols with C++ keywords and Arduino constants.
function completeGlobal(idx: CompletionIndex, prefixLower: string): Completion[] {
  const keywordOptions = CPP_KEYWORDS.map((label) => ({ label, type: 'keyword' }))
  const constantOptions = ARDUINO_CONSTS.map((label) => ({ label, type: 'constant' }))
  return collectCompletions(
    [idx.symbols.map(toCompletion), keywordOptions, constantOptions],
    prefixLower,
  )
}

export function arduinoCompletions(context: CompletionContext): CompletionResult | null {
  const idx = getCompletionIndex()

  const include = completeInclude(context, idx)
  if (include !== undefined) return include

  const word = context.matchBefore(WORD_RE)
  const from = word ? word.from : context.pos
  const prefix = word ? context.state.sliceDoc(word.from, word.to) : ''
  const lower = prefix.toLowerCase()

  // Member access also triggers right after the dot, when there is no partial
  // word yet.
  const member = completeMemberAccess(context, idx, from, lower)
  if (member !== undefined) return member

  if (!context.explicit && !lower) return null

  const options = completeGlobal(idx, lower)
  return options.length ? { from, options } : null
}
