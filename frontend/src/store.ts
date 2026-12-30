import { create } from 'zustand'
import * as API from './api'
import { setCompletionIndex } from './editor/symbols'
import type { main, toolchain } from '../wailsjs/go/models'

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

let consoleSeq = 0
function line(stream: ConsoleStream, text: string): ConsoleLine {
  return { id: ++consoleSeq, stream, text }
}

let jumpSeq = 0
const baseName = (p: string): string => p.split(/[\\/]/).pop() || p

const AUTO_SAVE_DELAY_MS = 1500
const AUTO_SAVE_KEY = 'freeduino.autosave'
let autoSaveTimer: ReturnType<typeof setTimeout> | null = null

function readAutoSave(): boolean {
  try {
    return localStorage.getItem(AUTO_SAVE_KEY) !== '0'
  } catch {
    return true
  }
}

interface State {
  // setup
  setup: main.SetupStatus | null
  setupProgress: string[]
  installing: boolean

  // workspace
  sketches: main.Sketch[]
  activeSketch: main.Sketch | null
  expandedSketch: string | null
  tabs: Tab[]
  activePath: string | null
  fileContents: Record<string, string>
  jump: { path: string; line: number; token: number } | null

  // boards / ports
  boards: toolchain.Board[]
  ports: toolchain.Port[]
  programmers: toolchain.Programmer[]
  fqbn: string
  port: string
  programmer: string

  // cores / libraries
  cores: toolchain.Core[]
  libraries: toolchain.Library[]

  // build
  building: boolean
  console: ConsoleLine[]

  // serial
  serialOpen: boolean
  serialPorts: string[]
  serialPort: string
  serialBaud: number
  serialBuffer: string

  // ui
  sidebarView: SidebarView
  bottomTab: BottomTab
  bottomOpen: boolean
  debugInfo: main.DebugInfo | null
  statusMessage: string
  errorMessage: string | null
  autoSave: boolean

  // actions
  init: () => Promise<void>
  installToolchain: () => Promise<void>
  refreshBuildTargets: () => Promise<void>

  loadSketches: () => Promise<void>
  openSketch: (name: string) => Promise<void>
  setExpandedSketch: (name: string | null) => void
  openFile: (path: string) => Promise<void>
  closeTab: (path: string) => void
  updateContent: (path: string, content: string) => void
  navigateToDefinition: (target: { file?: string; line?: number }) => Promise<void>
  clearJump: () => void
  saveActiveFile: () => Promise<void>
  saveAllFiles: () => Promise<void>
  loadCompletions: () => Promise<void>
  createSketch: (name: string) => Promise<void>
  newFile: (relPath: string) => Promise<void>
  deleteFile: (path: string) => Promise<void>
  deleteSketch: (name: string) => Promise<void>

  setFqbn: (fqbn: string) => void
  setPort: (port: string) => void
  setProgrammer: (programmer: string) => void

  compile: () => Promise<void>
  upload: () => Promise<void>
  cancelBuild: () => Promise<void>
  appendConsole: (stream: ConsoleStream, text: string) => void
  clearConsole: () => void

  loadCores: () => Promise<void>
  searchCores: (query: string) => Promise<void>
  loadLibraries: () => Promise<void>
  searchLibraries: (query: string) => Promise<void>
  runToolchainAction: (fn: () => Promise<main.BuildResult>, label: string) => Promise<void>

  refreshSerialPorts: () => Promise<void>
  applyDevicesChanged: (ev: DevicesChangedPayload) => void
  setSerialPort: (port: string) => void
  setSerialBaud: (baud: number) => void
  serialConnect: () => Promise<void>
  serialDisconnect: () => Promise<void>
  serialSend: (data: string) => Promise<void>
  appendSerial: (text: string) => void
  clearSerial: () => void

  setSidebarView: (view: SidebarView) => void
  setBottomTab: (tab: BottomTab) => void
  setBottomOpen: (open: boolean) => void
  setError: (msg: string | null) => void
  setAutoSave: (enabled: boolean) => void
  loadDebugInfo: () => Promise<void>
}

const errText = (e: unknown): string => {
  if (e instanceof Error) return e.message
  if (typeof e === 'string') return e
  try {
    return JSON.stringify(e)
  } catch {
    return String(e)
  }
}

export const useStore = create<State>((set, get) => ({
  setup: null,
  setupProgress: [],
  installing: false,

  sketches: [],
  activeSketch: null,
  expandedSketch: null,
  tabs: [],
  activePath: null,
  fileContents: {},
  jump: null,

  boards: [],
  ports: [],
  programmers: [],
  fqbn: '',
  port: '',
  programmer: '',

  cores: [],
  libraries: [],

  building: false,
  console: [],

  serialOpen: false,
  serialPorts: [],
  serialPort: '',
  serialBaud: 9600,
  serialBuffer: '',

  sidebarView: 'explorer',
  bottomTab: 'output',
  bottomOpen: true,
  debugInfo: null,
  statusMessage: '',
  errorMessage: null,
  autoSave: readAutoSave(),

  init: async () => {
    try {
      const setup = await API.GetSetupStatus()
      set({ setup })
      if (setup.ready) {
        await Promise.all([
          get().refreshBuildTargets(),
          get().loadSketches(),
          get().loadCores(),
          get().loadLibraries(),
          get().refreshSerialPorts(),
          get().loadDebugInfo(),
          get().loadCompletions(),
        ])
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
        await Promise.all([
          get().refreshBuildTargets(),
          get().loadSketches(),
          get().loadCores(),
          get().loadLibraries(),
          get().refreshSerialPorts(),
          get().loadCompletions(),
        ])
      }
    } catch (e) {
      set({ installing: false, errorMessage: errText(e) })
    }
  },

  refreshBuildTargets: async () => {
    try {
      const [boards, ports, programmers] = await Promise.all([
        API.ListBoards().catch(() => [] as toolchain.Board[]),
        API.ListPorts().catch(() => [] as toolchain.Port[]),
        API.ListProgrammers().catch(() => [] as toolchain.Programmer[]),
      ])
      let fqbn = get().fqbn
      if (!fqbn && boards.length) {
        const preferred =
          boards.find((b) => b.fqbn === 'arduino:avr:uno') ??
          boards.find((b) => b.fqbn.startsWith('arduino:avr')) ??
          boards[0]
        fqbn = preferred.fqbn
      }
      let port = get().port
      if (!port && ports.length) {
        port = ports[0].address
      }
      set({ boards, ports, programmers, fqbn, port })
    } catch (e) {
      set({ errorMessage: errText(e) })
    }
  },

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

  loadCompletions: async () => {
    try {
      const idx = await API.GetCompletionIndex()
      setCompletionIndex(idx as unknown as Parameters<typeof setCompletionIndex>[0])
    } catch {
      /* completions are optional */
    }
  },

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

  setFqbn: (fqbn) => set({ fqbn }),
  setPort: (port) => set({ port }),
  setProgrammer: (programmer) => set({ programmer }),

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
      const next: Partial<State> = { serialPorts }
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
}))

// scheduleAutoSave debounces writing a single file after edits. It only arms a
// timer when auto-save is enabled and clears the tab's dirty flag once the
// write succeeds, unless the content changed again while the save was in flight.
function scheduleAutoSave(path: string) {
  if (!useStore.getState().autoSave) return
  if (autoSaveTimer) clearTimeout(autoSaveTimer)
  autoSaveTimer = setTimeout(() => {
    autoSaveTimer = null
    const state = useStore.getState()
    const tab = state.tabs.find((t) => t.path === path)
    if (!tab || !tab.dirty || tab.external) return
    const content = state.fileContents[path] ?? ''
    API.SaveFile(path, content)
      .then(() => {
        useStore.setState((s) => ({
          tabs: s.tabs.map((t) =>
            t.path === path && s.fileContents[path] === content ? { ...t, dirty: false } : t,
          ),
        }))
      })
      .catch((e) => useStore.setState({ errorMessage: errText(e) }))
  }, AUTO_SAVE_DELAY_MS)
}
