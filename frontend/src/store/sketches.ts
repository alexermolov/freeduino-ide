import * as API from '../api'
import { errText } from './helpers'
import type { StoreState } from './types'
import type { StateCreator } from 'zustand'
import type { main } from '../../wailsjs/go/models'

export interface SketchesSlice {
  sketches: main.Sketch[]
  activeSketch: main.Sketch | null
  expandedSketch: string | null

  loadSketches: () => Promise<void>
  openSketch: (name: string) => Promise<void>
  setExpandedSketch: (name: string | null) => void
  createSketch: (name: string) => Promise<void>
  newFile: (relPath: string) => Promise<void>
  deleteFile: (path: string) => Promise<void>
  deleteSketch: (name: string) => Promise<void>
}

export const createSketchesSlice: StateCreator<StoreState, [], [], SketchesSlice> = (set, get) => ({
  sketches: [],
  activeSketch: null,
  expandedSketch: null,

  loadSketches: async () => {
    try {
      const sketches = await API.ListSketches()
      set({ sketches })
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  openSketch: async (name: string) => {
    try {
      const sketch = await API.OpenSketch(name)
      set({ activeSketch: sketch, expandedSketch: name })
      const ino =
        sketch.files.find((f) => f.name === `${name}.ino`) ??
        sketch.files.find((f) => f.ext === 'ino') ??
        sketch.files[0]
      if (ino) await get().openFile(ino.path)
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  setExpandedSketch: (name) => set({ expandedSketch: name }),

  createSketch: async (name: string) => {
    try {
      const sketch = await API.CreateSketch(name)
      await get().loadSketches()
      set({ activeSketch: sketch, expandedSketch: sketch.name })
      const ino = sketch.files.find((f) => f.ext === 'ino')
      if (ino) await get().openFile(ino.path)
      set({ statusMessage: `Created sketch ${sketch.name}` })
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  newFile: async (relPath: string) => {
    try {
      await API.NewFile(relPath)
      const active = get().activeSketch
      if (active) {
        const sketch = await API.OpenSketch(active.name)
        set({ activeSketch: sketch })
      }
      await get().openFile(relPath)
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  deleteFile: async (path: string) => {
    try {
      await API.DeleteFile(path)
      get().closeTab(path)
      const active = get().activeSketch
      if (active) {
        const sketch = await API.OpenSketch(active.name)
        set({ activeSketch: sketch })
      }
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  deleteSketch: async (name: string) => {
    try {
      await API.DeleteSketch(name)
      set((state) => {
        const tabs = state.tabs.filter((t) => !t.path.startsWith(name + '/'))
        const fileContents: Record<string, string> = {}
        for (const [k, v] of Object.entries(state.fileContents)) {
          if (!k.startsWith(name + '/')) fileContents[k] = v
        }
        const activePath =
          state.activePath && tabs.some((t) => t.path === state.activePath)
            ? state.activePath
            : tabs.length
              ? tabs[tabs.length - 1].path
              : null
        return {
          tabs,
          fileContents,
          activePath,
          activeSketch: state.activeSketch?.name === name ? null : state.activeSketch,
        }
      })
      await get().loadSketches()
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },
})
