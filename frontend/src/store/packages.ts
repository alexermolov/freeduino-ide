import * as API from '../api'
import { errText } from './helpers'
import type { StoreState } from './types'
import type { StateCreator } from 'zustand'
import type { toolchain } from '../../wailsjs/go/models'

export interface PackagesSlice {
  cores: toolchain.Core[]
  libraries: toolchain.Library[]

  loadCores: () => Promise<void>
  searchCores: (query: string) => Promise<void>
  loadLibraries: () => Promise<void>
  searchLibraries: (query: string) => Promise<void>
}

export const createPackagesSlice: StateCreator<StoreState, [], [], PackagesSlice> = (set, get) => ({
  cores: [],
  libraries: [],

  loadCores: async () => {
    try {
      set({ cores: await API.ListCores() })
    } catch {
      /* toolchain may be missing; ignore */
    }
  },

  searchCores: async (query: string) => {
    try {
      if (!query.trim()) {
        await get().loadCores()
        return
      }
      set({ cores: await API.SearchCores(query.trim()) })
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  loadLibraries: async () => {
    try {
      set({ libraries: await API.ListLibraries() })
    } catch {
      /* ignore */
    }
  },

  searchLibraries: async (query: string) => {
    try {
      if (!query.trim()) {
        await get().loadLibraries()
        return
      }
      set({ libraries: await API.SearchLibraries(query.trim()) })
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },
})
