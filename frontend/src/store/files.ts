import * as API from '../api'
import { AUTO_SAVE_DELAY_MS } from './autosave'
import { baseName, errText } from './helpers'
import type { StoreState, Tab } from './types'
import type { StateCreator } from 'zustand'

export interface FilesSlice {
  tabs: Tab[]
  activePath: string | null
  fileContents: Record<string, string>
  jump: { path: string; line: number; token: number } | null

  openFile: (path: string) => Promise<void>
  closeTab: (path: string) => void
  updateContent: (path: string, content: string) => void
  navigateToDefinition: (target: { file?: string; line?: number }) => Promise<void>
  clearJump: () => void
  saveActiveFile: () => Promise<void>
  saveAllFiles: () => Promise<void>
}

export const createFilesSlice: StateCreator<StoreState, [], [], FilesSlice> = (set, get) => {
  let jumpSeq = 0
  let autoSaveTimer: ReturnType<typeof setTimeout> | null = null

  // scheduleAutoSave debounces writing a single file after edits. It only arms a
  // timer when auto-save is enabled and clears the tab's dirty flag once the
  // write succeeds, unless the content changed again while the save was in flight.
  const scheduleAutoSave = (path: string) => {
    if (!get().autoSave) return
    if (autoSaveTimer) clearTimeout(autoSaveTimer)
    autoSaveTimer = setTimeout(() => {
      autoSaveTimer = null
      const state = get()
      const tab = state.tabs.find((t) => t.path === path)
      if (!tab || !tab.dirty || tab.external) return
      const content = state.fileContents[path] ?? ''
      API.SaveFile(path, content)
        .then(() => {
          set((s) => ({
            tabs: s.tabs.map((t) =>
              t.path === path && s.fileContents[path] === content ? { ...t, dirty: false } : t,
            ),
          }))
        })
        .catch((e) => set({ errorMessage: errText(e) }))
    }, AUTO_SAVE_DELAY_MS)
  }

  return {
    tabs: [],
    activePath: null,
    fileContents: {},
    jump: null,

    openFile: async (path: string) => {
      const existing = get().tabs.find((t) => t.path === path)
      if (existing) {
        set({ activePath: path })
        return
      }
      try {
        const content = await API.ReadFile(path)
        const name = path.split('/').pop() ?? path
        set((state) => ({
          tabs: [...state.tabs, { path, name, dirty: false }],
          fileContents: { ...state.fileContents, [path]: content },
          activePath: path,
        }))
      } catch (e) {
        set({ errorMessage: errText(e) })
      }
    },

    closeTab: (path: string) => {
      set((state) => {
        const tabs = state.tabs.filter((t) => t.path !== path)
        const fileContents = { ...state.fileContents }
        delete fileContents[path]
        let activePath = state.activePath
        if (activePath === path) {
          activePath = tabs.length ? tabs[tabs.length - 1].path : null
        }
        return { tabs, fileContents, activePath }
      })
    },

    updateContent: (path: string, content: string) => {
      const tab = get().tabs.find((t) => t.path === path)
      if (tab?.external) return
      set((state) => ({
        fileContents: { ...state.fileContents, [path]: content },
        tabs: state.tabs.map((t) => (t.path === path ? { ...t, dirty: true } : t)),
      }))
      scheduleAutoSave(path)
    },

    navigateToDefinition: async (target) => {
      if (!target.line) return
      const line = target.line
      const path = target.file ?? get().activePath
      if (!path) return
      const existing = get().tabs.find((t) => t.path === path)
      if (existing) {
        set({ activePath: path, jump: { path, line, token: ++jumpSeq } })
        return
      }
      try {
        const content = await API.ReadExternalFile(path)
        set((state) => ({
          tabs: [...state.tabs, { path, name: baseName(path), dirty: false, external: true }],
          fileContents: { ...state.fileContents, [path]: content },
          activePath: path,
          jump: { path, line, token: ++jumpSeq },
        }))
      } catch (e) {
        set({ errorMessage: errText(e) })
      }
    },

    clearJump: () => set({ jump: null }),

    saveActiveFile: async () => {
      const { activePath, fileContents, tabs } = get()
      if (!activePath) return
      if (tabs.find((t) => t.path === activePath)?.external) return
      try {
        await API.SaveFile(activePath, fileContents[activePath] ?? '')
        set((state) => ({
          tabs: state.tabs.map((t) => (t.path === activePath ? { ...t, dirty: false } : t)),
          statusMessage: `Saved ${activePath}`,
        }))
      } catch (e) {
        set({ errorMessage: errText(e) })
      }
    },

    // saveAllFiles writes every dirty tab so builds never use stale content.
    saveAllFiles: async () => {
      const { tabs, fileContents } = get()
      const dirty = tabs.filter((t) => t.dirty && !t.external)
      if (dirty.length === 0) return
      try {
        for (const t of dirty) {
          await API.SaveFile(t.path, fileContents[t.path] ?? '')
        }
        set((state) => ({
          tabs: state.tabs.map((t) => (t.dirty && !t.external ? { ...t, dirty: false } : t)),
        }))
      } catch (e) {
        set({ errorMessage: errText(e) })
        throw e
      }
    },
  }
}
