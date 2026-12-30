import * as API from '../api'
import { errText } from './helpers'
import type { DevicesChangedPayload, StoreState } from './types'
import type { StateCreator } from 'zustand'

export interface SerialSlice {
  serialOpen: boolean
  serialPorts: string[]
  serialPort: string
  serialBaud: number
  serialBuffer: string

  refreshSerialPorts: () => Promise<void>
  applyDevicesChanged: (ev: DevicesChangedPayload) => void
  setSerialPort: (port: string) => void
  setSerialBaud: (baud: number) => void
  serialConnect: () => Promise<void>
  serialDisconnect: () => Promise<void>
  serialSend: (data: string) => Promise<void>
  appendSerial: (text: string) => void
  clearSerial: () => void
}

export const createSerialSlice: StateCreator<StoreState, [], [], SerialSlice> = (set, get) => ({
  serialOpen: false,
  serialPorts: [],
  serialPort: '',
  serialBaud: 9600,
  serialBuffer: '',

  refreshSerialPorts: async () => {
    try {
      const serialPorts = await API.SerialListPorts()
      set((state) => ({
        serialPorts,
        serialPort: state.serialPort || serialPorts[0] || '',
      }))
    } catch {
      /* ignore */
    }
  },

  applyDevicesChanged: (ev) => {
    const serialPorts = Array.isArray(ev?.serialPorts)
      ? ev.serialPorts.map((p) => String(p))
      : []
    const ports = ev?.portsValid && Array.isArray(ev.ports) ? ev.ports : null
    set((state) => {
      const next: Partial<StoreState> = { serialPorts }
      if (!state.serialPort || !serialPorts.includes(state.serialPort)) {
        next.serialPort = serialPorts[0] ?? ''
      }
      if (ports) {
        next.ports = ports
        if (!state.port || !ports.some((p) => p.address === state.port)) {
          next.port = ports[0]?.address ?? ''
        }
      }
      return next
    })
  },

  setSerialPort: (port) => set({ serialPort: port }),
  setSerialBaud: (baud) => set({ serialBaud: baud }),

  serialConnect: async () => {
    const { serialPort, serialBaud } = get()
    if (!serialPort) {
      set({ errorMessage: 'Select a serial port first' })
      return
    }
    try {
      await API.SerialOpen(serialPort, serialBaud)
      set({
        serialOpen: true,
        bottomOpen: true,
        bottomTab: 'serial',
        statusMessage: `Serial connected: ${serialPort} @ ${serialBaud}`,
      })
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  serialDisconnect: async () => {
    try {
      await API.SerialClose()
    } catch {
      /* ignore */
    }
    set({ serialOpen: false, statusMessage: 'Serial disconnected' })
  },

  serialSend: async (data: string) => {
    try {
      await API.SerialSend(data)
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

  appendSerial: (text) => {
    set((state) => ({ serialBuffer: (state.serialBuffer + text).slice(-100000) }))
  },

  clearSerial: () => set({ serialBuffer: '' }),
})
