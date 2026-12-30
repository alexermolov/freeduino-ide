import * as API from '../api'
import { line } from './console'
import { errText } from './helpers'
import type { ConsoleLine, ConsoleStream, StoreState } from './types'
import type { StateCreator } from 'zustand'
import type { main } from '../../wailsjs/go/models'

export interface BuildSlice {
  building: boolean
  console: ConsoleLine[]

  compile: () => Promise<void>
  upload: () => Promise<void>
  cancelBuild: () => Promise<void>
  appendConsole: (stream: ConsoleStream, text: string) => void
  clearConsole: () => void
  runToolchainAction: (fn: () => Promise<main.BuildResult>, label: string) => Promise<void>
}

export const createBuildSlice: StateCreator<StoreState, [], [], BuildSlice> = (set, get) => ({
  building: false,
  console: [],

  compile: async () => {
    const { activeSketch, fqbn, building } = get()
    if (building) return
    if (!activeSketch) {
      set({ errorMessage: 'No sketch is open' })
      return
    }
    if (!fqbn) {
      set({ errorMessage: 'No board selected' })
      return
    }
    await get().saveAllFiles()
    set((state) => ({
      building: true,
      bottomOpen: true,
      bottomTab: 'output',
      console: [
        ...state.console,
        line('info', `-- Verify ${activeSketch.name} for ${fqbn} --`),
      ],
    }))
    try {
      const req: main.BuildRequest = { sketch: activeSketch.name, fqbn, verbose: false }
      const res = await API.Compile(req)
      set((state) => ({
        building: false,
        statusMessage: res.success ? 'Build succeeded' : 'Build failed',
        console: [
          ...state.console,
          line(res.success ? 'info' : 'error', res.success ? '✔ Build succeeded' : '✖ Build failed'),
        ],
      }))
    } catch (e) {
      set((state) => ({
        building: false,
        statusMessage: 'Build error',
        console: [...state.console, line('error', errText(e))],
      }))
    }
  },

  upload: async () => {
    const { activeSketch, fqbn, port, programmer, building, serialOpen } = get()
    if (building) return
    if (!activeSketch) {
      set({ errorMessage: 'No sketch is open' })
      return
    }
    if (!fqbn) {
      set({ errorMessage: 'No board selected' })
      return
    }
    if (!port) {
      set({ errorMessage: 'No port selected' })
      return
    }
    if (serialOpen) {
      await get().serialDisconnect()
    }
    await get().saveAllFiles()
    set((state) => ({
      building: true,
      bottomOpen: true,
      bottomTab: 'output',
      console: [
        ...state.console,
        line('info', `-- Upload ${activeSketch.name} to ${port} (${fqbn}) --`),
      ],
    }))
    try {
      const req: main.BuildRequest = {
        sketch: activeSketch.name,
        fqbn,
        port,
        programmer: programmer || undefined,
        verbose: false,
      }
      const res = await API.Upload(req)
      set((state) => ({
        building: false,
        statusMessage: res.success ? 'Upload succeeded' : 'Upload failed',
        console: [
          ...state.console,
          line(res.success ? 'info' : 'error', res.success ? '✔ Upload succeeded' : '✖ Upload failed'),
        ],
      }))
    } catch (e) {
      set((state) => ({
        building: false,
        statusMessage: 'Upload error',
        console: [...state.console, line('error', errText(e))],
      }))
    }
  },

  cancelBuild: async () => {
    try {
      await API.CancelBuild()
    } catch {
      /* ignore */
    }
  },

  appendConsole: (stream, text) => {
    set((state) => ({
      console: [...state.console.slice(-2000), line(stream, text)],
    }))
  },

  clearConsole: () => set({ console: [] }),

  runToolchainAction: async (fn, label) => {
    set((state) => ({
      building: true,
      bottomOpen: true,
      bottomTab: 'output',
      console: [...state.console, line('info', `-- ${label} --`)],
    }))
    try {
      const res = await fn()
      if (res.success) {
        void get().loadCompletions()
      }
      set((state) => ({
        building: false,
        statusMessage: res.success ? `${label} succeeded` : `${label} failed`,
        console: [
          ...state.console,
          line(res.success ? 'info' : 'error', `${label}: ${res.success ? 'done' : 'failed'}`),
        ],
      }))
    } catch (e) {
      set((state) => ({
        building: false,
        console: [...state.console, line('error', errText(e))],
      }))
    }
  },
})
