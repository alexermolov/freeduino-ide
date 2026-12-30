import type { ConsoleLine, ConsoleStream } from './types'

let consoleSeq = 0

// line creates a console output line with a monotonically increasing id.
export function line(stream: ConsoleStream, text: string): ConsoleLine {
  return { id: ++consoleSeq, stream, text }
}
