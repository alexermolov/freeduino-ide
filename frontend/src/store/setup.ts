import * as API from '../api'
import { errText } from './helpers'
import type { StoreState } from './types'
import type { StateCreator } from 'zustand'
import type { main } from '../../wailsjs/go/models'

export interface SetupSlice {
  setup: main.SetupStatus | null
  setupProgress: string[]
  installing: boolean

  init: () => Promise<void>
  installToolchain: () => Promise<void>
}

// loadProjectData refreshes all workspace data once the toolchain is ready.
function loadProjectData(get: () => StoreState): Promise<unknown> {
  return Promise.all([
    get().refreshBuildTargets(),
    get().loadSketches(),
    get().loadCores(),
    get().loadLibraries(),
    get().refreshSerialPorts(),
    get().loadDebugInfo(),
    get().loadCompletions(),
  ])
}

export const createSetupSlice: StateCreator<StoreState, [], [], SetupSlice> = (set, get) => ({
  setup: null,
  setupProgress: [],
  installing: false,

  init: async () => {
    try {
      const setup = await API.GetSetupStatus()
      set({ setup })
      if (setup.ready) {
        await loadProjectData(get)
      }
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  installToolchain: async () => {
    set({ installing: true, setupProgress: [], errorMessage: null })
    try {
      const setup = await API.SelectToolchainBinary()
      set({ setup, installing: false })
      if (setup.ready) {
        await loadProjectData(get)
      }
    } catch (e) {
      set({ installing: false, errorMessage: errText(e) })
    }
  },
})
