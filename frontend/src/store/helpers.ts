export const errText = (e: unknown): string => {
  if (e instanceof Error) return e.message
  if (typeof e === 'string') return e
  try {
    return JSON.stringify(e)
  } catch {
    return String(e)
  }
}

export const baseName = (p: string): string => p.split(/[\\/]/).pop() || p
