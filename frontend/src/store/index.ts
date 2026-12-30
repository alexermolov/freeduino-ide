import { create } from 'zustand'
import { createSetupSlice } from './setup'
import { createTargetsSlice } from './targets'
import { createPackagesSlice } from './packages'
import { createSketchesSlice } from './sketches'
import { createFilesSlice } from './files'
import { createBuildSlice } from './build'
import { createSerialSlice } from './serial'
import { createCompletionsSlice } from './completions'
import { createUiSlice } from './ui'
import type { StoreState } from './types'

export type {
  Tab,
  ConsoleStream,
  ConsoleLine,
  SidebarView,
  BottomTab,
  DevicesChangedPayload,
} from './types'

export const useStore = create<StoreState>()((...a) => ({
  ...createSetupSlice(...a),
  ...createTargetsSlice(...a),
  ...createPackagesSlice(...a),
  ...createSketchesSlice(...a),
  ...createFilesSlice(...a),
  ...createBuildSlice(...a),
  ...createSerialSlice(...a),
  ...createCompletionsSlice(...a),
  ...createUiSlice(...a),
}))
