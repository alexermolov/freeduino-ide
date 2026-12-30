export const AUTO_SAVE_DELAY_MS = 1500
export const AUTO_SAVE_KEY = 'freeduino.autosave'

export function readAutoSave(): boolean {
  try {
    return localStorage.getItem(AUTO_SAVE_KEY) !== '0'
  } catch {
    return true
  }
}
