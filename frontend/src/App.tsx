import { useEffect } from 'react'
import { X } from 'lucide-react'
import Toolbar from './components/Toolbar'
import Sidebar from './components/Sidebar'
import EditorArea from './components/EditorArea'
import BottomPanel from './components/BottomPanel'
import StatusBar from './components/StatusBar'
import SetupOverlay from './components/SetupOverlay'
import { useStore } from './store'
import { EventsOn } from './api'

export default function App() {
  const init = useStore((s) => s.init)
  const errorMessage = useStore((s) => s.errorMessage)
  const setError = useStore((s) => s.setError)

  useEffect(() => {
    init()

    const offBuild = EventsOn('build:output', (ev: any) => {
      if (ev && typeof ev === 'object') {
        useStore
          .getState()
          .appendConsole(ev.stream === 'stderr' ? 'stderr' : 'stdout', String(ev.text ?? ''))
      }
    })
    const offSerial = EventsOn('serial:data', (data: any) => {
      useStore.getState().appendSerial(String(data ?? ''))
    })
    const offSerialState = EventsOn('serial:state', (st: any) => {
      useStore.setState({ serialOpen: !!st?.open })
    })
    const offSetup = EventsOn('setup:progress', (msg: any) => {
      useStore.setState((s) => ({ setupProgress: [...s.setupProgress, String(msg ?? '')] }))
    })
    const offDevices = EventsOn('devices:changed', (ev: any) => {
      useStore.getState().applyDevicesChanged(ev ?? {})
    })

    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault()
        useStore.getState().saveActiveFile()
      }
    }
    window.addEventListener('keydown', onKey)

    return () => {
      try {
        if (typeof offBuild === 'function') offBuild()
        if (typeof offSerial === 'function') offSerial()
        if (typeof offSerialState === 'function') offSerialState()
        if (typeof offSetup === 'function') offSetup()
        if (typeof offDevices === 'function') offDevices()
      } catch {
        /* ignore */
      }
      window.removeEventListener('keydown', onKey)
    }
  }, [init])

  return (
    <div className="app">
      <Toolbar />
      {errorMessage && (
        <div className="error-bar">
          <span>{errorMessage}</span>
          <button className="icon-btn" onClick={() => setError(null)}>
            <X size={14} />
          </button>
        </div>
      )}
      <div className="workspace">
        <Sidebar />
        <EditorArea />
      </div>
      <BottomPanel />
      <StatusBar />
      <SetupOverlay />
    </div>
  )
}
