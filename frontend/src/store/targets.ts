import * as API from '../api'
import { errText } from './helpers'
import type { StoreState } from './types'
import type { StateCreator } from 'zustand'
import type { toolchain } from '../../wailsjs/go/models'

export interface TargetsSlice {
  boards: toolchain.Board[]
  ports: toolchain.Port[]
  programmers: toolchain.Programmer[]
  fqbn: string
  port: string
  programmer: string

  refreshBuildTargets: () => Promise<void>
  setFqbn: (fqbn: string) => void
  setPort: (port: string) => void
  setProgrammer: (programmer: string) => void
}

function pickDefaultBoard(boards: toolchain.Board[]): string {
  const preferred =
    boards.find((b) => b.fqbn === 'arduino:avr:uno') ??
    boards.find((b) => b.fqbn.startsWith('arduino:avr')) ??
    boards[0]
  return preferred?.fqbn ?? ''
}

export const createTargetsSlice: StateCreator<StoreState, [], [], TargetsSlice> = (set, get) => ({
  boards: [],
  ports: [],
  programmers: [],
  fqbn: '',
  port: '',
  programmer: '',

  refreshBuildTargets: async () => {
    try {
      const [boards, ports, programmers] = await Promise.all([
        API.ListBoards().catch(() => [] as toolchain.Board[]),
        API.ListPorts().catch(() => [] as toolchain.Port[]),
        API.ListProgrammers().catch(() => [] as toolchain.Programmer[]),
      ])
      const { fqbn: currentFqbn, port: currentPort } = get()
      const fqbn = boards.some((b) => b.fqbn === currentFqbn)
        ? currentFqbn
        : pickDefaultBoard(boards)
      const port = ports.some((p) => p.address === currentPort)
        ? currentPort
        : ports[0]?.address || ''
      set({ boards, ports, programmers, fqbn, port })
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  setFqbn: (fqbn) => set({ fqbn }),
  setPort: (port) => set({ port }),
  setProgrammer: (programmer) => set({ programmer }),
})
