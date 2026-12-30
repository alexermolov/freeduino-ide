import * as API from '../api'
import { setCompletionIndex } from '../editor/symbols'
import type { StoreState } from './types'
import type { StateCreator } from 'zustand'

export interface CompletionsSlice {
  loadCompletions: () => Promise<void>
}

export const createCompletionsSlice: StateCreator<StoreState, [], [], CompletionsSlice> = () => ({
  loadCompletions: async () => {
    try {
      const idx = await API.GetCompletionIndex()
      setCompletionIndex(idx as unknown as Parameters<typeof setCompletionIndex>[0])
    } catch {
      /* completions are optional */
    }
  },
})
