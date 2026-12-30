// Shared symbol index scanned from installed libraries and cores. Used by
// autocompletion, signature help and go-to-definition.

export interface CompletionSymbol {
  label: string
  kind: string
  detail?: string
  params?: string[]
  file?: string
  line?: number
}

export interface CompletionIndex {
  symbols: CompletionSymbol[]
  members: Record<string, CompletionSymbol[]>
  instances: Record<string, string>
  headers: string[]
}

const EMPTY: CompletionIndex = { symbols: [], members: {}, instances: {}, headers: [] }
let index: CompletionIndex = EMPTY

export function setCompletionIndex(next: Partial<CompletionIndex> | null | undefined) {
  if (!next) {
    index = EMPTY
    return
  }
  index = {
    symbols: next.symbols ?? [],
    members: next.members ?? {},
    instances: next.instances ?? {},
    headers: next.headers ?? [],
  }
}

export function getCompletionIndex(): CompletionIndex {
  return index
}

// resolveMembers returns the members of the class/namespace referenced by
// `target` (resolving known global object instances to their class).
export function resolveMembers(target: string, idx: CompletionIndex = index): CompletionSymbol[] {
  const cls = idx.instances[target]
  return (cls && idx.members[cls]) || idx.members[target] || []
}

// findSymbolsByLabel returns every indexed symbol with the given label.
export function findSymbolsByLabel(
  label: string,
  idx: CompletionIndex = index,
): CompletionSymbol[] {
  return idx.symbols.filter((s) => s.label === label)
}
