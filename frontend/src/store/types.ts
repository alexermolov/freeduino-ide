import type { toolchain } from '../../wailsjs/go/models'
import type { SetupSlice } from './setup'
import type { TargetsSlice } from './targets'
import type { PackagesSlice } from './packages'
import type { SketchesSlice } from './sketches'
import type { FilesSlice } from './files'
import type { BuildSlice } from './build'
import type { SerialSlice } from './serial'
import type { CompletionsSlice } from './completions'
import type { UiSlice } from './ui'

export interface Tab {
  path: string
  name: string
  dirty: boolean
  external?: boolean
}

export type ConsoleStream = 'stdout' | 'stderr' | 'info' | 'error'

export interface ConsoleLine {
  id: number
  stream: ConsoleStream
  text: string
}

export type SidebarView = 'explorer' | 'boards' | 'libraries' | 'debug'
export type BottomTab = 'output' | 'serial'

export interface DevicesChangedPayload {
  ports?: toolchain.Port[]
  serialPorts?: string[]
  portsValid?: boolean
}

// StoreState is the composition of every domain slice.
export type StoreState = SetupSlice &
  TargetsSlice &
  PackagesSlice &
  SketchesSlice &
  FilesSlice &
  BuildSlice &
  SerialSlice &
  CompletionsSlice &
  UiSlice
