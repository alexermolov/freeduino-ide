import { Completion, CompletionContext, CompletionResult } from '@codemirror/autocomplete'
import { CompletionSymbol, getCompletionIndex, resolveMembers } from './symbols'

const CPP_KEYWORDS = [
  'void', 'int', 'unsigned', 'signed', 'long', 'short', 'char', 'bool', 'float', 'double',
  'const', 'static', 'volatile', 'struct', 'class', 'enum', 'typedef', 'namespace', 'template',
  'public', 'private', 'protected', 'virtual', 'inline', 'extern', 'return', 'if', 'else',
  'for', 'while', 'do', 'switch', 'case', 'break', 'continue', 'default', 'true', 'false',
  'nullptr', 'sizeof', 'new', 'delete', 'this', 'using', 'auto',
  'uint8_t', 'uint16_t', 'uint32_t', 'int8_t', 'int16_t', 'int32_t', 'size_t', 'String', 'byte', 'boolean',
]

const ARDUINO_CONSTS = [
  'HIGH', 'LOW', 'INPUT', 'OUTPUT', 'INPUT_PULLUP', 'LED_BUILTIN',
  'A0', 'A1', 'A2', 'A3', 'A4', 'A5', 'A6', 'A7',
  'pinMode', 'digitalWrite', 'digitalRead', 'analogRead', 'analogWrite',
  'delay', 'delayMicroseconds', 'millis', 'micros', 'map', 'constrain', 'min', 'max',
  'Serial', 'Serial1', 'Serial2', 'Serial3', 'Wire', 'SPI', 'EEPROM',
  'setup', 'loop',
]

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

const wordRe = /[A-Za-z_]\w*/
const ACCESS_RE = /([A-Za-z_]\w*)\s*(?:\.|->|::)\s*$/
const INCLUDE_RE = /^\s*#\s*include\s*([<"])([^\s<>"]*)$/
const MAX_OPTIONS = 400

function startsWithCI(label: string, prefix: string): boolean {
  return label.length >= prefix.length && label.slice(0, prefix.length).toLowerCase() === prefix
}

function buildOptions(symbols: CompletionSymbol[], prefixLower: string): Completion[] {
  const seen = new Set<string>()
  const out: Completion[] = []
  for (const s of symbols) {
    if (!s.label || seen.has(s.label)) continue
    if (prefixLower && !startsWithCI(s.label, prefixLower)) continue
    seen.add(s.label)
    out.push(toCompletion(s))
    if (out.length >= MAX_OPTIONS) break
  }
  return out
}

export function arduinoCompletions(context: CompletionContext): CompletionResult | null {
  const idx = getCompletionIndex()

  // `#include <...>` / `#include "..."`: suggest header names from the
  // installed libraries and cores.
  const lineStart = context.state.doc.lineAt(context.pos).from
  const lineBefore = context.state.sliceDoc(lineStart, context.pos)
  const inc = INCLUDE_RE.exec(lineBefore)
  if (inc) {
    const prefix = inc[2]
    if (!prefix && !context.explicit) return null
    const from = context.pos - prefix.length
    const options = buildOptions(
      idx.headers.map((h) => ({ label: h, kind: 'header' })),
      prefix.toLowerCase(),
    )
    return options.length ? { from, options } : null
  }

  const word = context.matchBefore(wordRe)
  const from = word ? word.from : context.pos
  const prefix = word ? context.state.sliceDoc(word.from, word.to) : ''
  const lower = prefix.toLowerCase()

  // Member access: obj. / obj-> / ns::  (also triggers right after the dot,
  // when there is no partial word yet).
  const before = context.state.sliceDoc(Math.max(0, from - 300), from)
  const access = ACCESS_RE.exec(before)
  if (access) {
    const members = resolveMembers(access[1], idx)
    if (!members.length) return null
    const options = buildOptions(members, lower)
    return options.length ? { from, options } : null
  }

  if (!word && !context.explicit) return null
  if (!lower && !context.explicit) return null

  const options: Completion[] = []
  const seen = new Set<string>()
  const push = (c: Completion): boolean => {
    if (seen.has(c.label)) return false
    seen.add(c.label)
    options.push(c)
    return options.length >= MAX_OPTIONS
  }

  for (const s of idx.symbols) {
    if (lower && !startsWithCI(s.label, lower)) continue
    if (push(toCompletion(s))) break
  }
  if (options.length < MAX_OPTIONS) {
    for (const k of CPP_KEYWORDS) {
      if (lower && !startsWithCI(k, lower)) continue
      if (push({ label: k, type: 'keyword' })) break
    }
  }
  if (options.length < MAX_OPTIONS) {
    for (const k of ARDUINO_CONSTS) {
      if (lower && !startsWithCI(k, lower)) continue
      if (push({ label: k, type: 'constant' })) break
    }
  }

  return options.length ? { from, options } : null
}
