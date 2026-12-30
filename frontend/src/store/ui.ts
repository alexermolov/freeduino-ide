import * as API from '../api'
import { AUTO_SAVE_KEY, readAutoSave } from './autosave'
import type { BottomTab, SidebarView, StoreState } from './types'
import type { StateCreator } from 'zustand'
import type { main } from '../../wailsjs/go/models'

export interface UiSlice {
  sidebarView: SidebarView
  bottomTab: BottomTab
  bottomOpen: boolean
  debugInfo: main.DebugInfo | null
  statusMessage: string
  errorMessage: string | null
  autoSave: boolean

  setSidebarView: (view: SidebarView) => void
  setBottomTab: (tab: BottomTab) => void
  setBottomOpen: (open: boolean) => void
  setError: (msg: string | null) => void
  setAutoSave: (enabled: boolean) => void
  loadDebugInfo: () => Promise<void>
}

export const createUiSlice: StateCreator<StoreState, [], [], UiSlice> = (set) => ({
  sidebarView: 'explorer',
  bottomTab: 'output',
  bottomOpen: true,
  debugInfo: null,
  statusMessage: '',
  errorMessage: null,
  autoSave: readAutoSave(),

  setSidebarView: (view) => set({ sidebarView: view }),
  setBottomTab: (tab) => set({ bottomTab: tab, bottomOpen: true }),
  setBottomOpen: (open) => set({ bottomOpen: open }),
  setError: (msg) => set({ errorMessage: msg }),
  setAutoSave: (enabled) => {
    try {
      localStorage.setItem(AUTO_SAVE_KEY, enabled ? '1' : '0')
    } catch {
      /* ignore storage errors */
    }
    set({ autoSave: enabled })
  },

  loadDebugInfo: async () => {
    try {
      set({ debugInfo: await API.GetDebugInfo() })
    } catch {
      /* ignore */
    }
  },
})
