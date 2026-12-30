import { useStore } from '../store'

export default function StatusBar() {
  const setup = useStore((s) => s.setup)
  const activeSketch = useStore((s) => s.activeSketch)
  const fqbn = useStore((s) => s.fqbn)
  const port = useStore((s) => s.port)
  const building = useStore((s) => s.building)
  const serialOpen = useStore((s) => s.serialOpen)
  const statusMessage = useStore((s) => s.statusMessage)
  const autoSave = useStore((s) => s.autoSave)
  const setAutoSave = useStore((s) => s.setAutoSave)

  return (
    <footer className="statusbar">
      <span className={`status-dot ${setup?.ready ? 'ok' : 'bad'}`} />
      <span>
        {setup?.ready
          ? `arduino-cli ${setup.version ?? ''}`.trim()
          : 'arduino-cli not installed'}
      </span>
      {activeSketch && <span className="sep">|</span>}
      {activeSketch && <span>Sketch: {activeSketch.name}</span>}
      {fqbn && (
        <>
          <span className="sep">|</span>
          <span>Board: {fqbn}</span>
        </>
      )}
      {port && (
        <>
          <span className="sep">|</span>
          <span>Port: {port}</span>
        </>
      )}
      {serialOpen && (
        <>
          <span className="sep">|</span>
          <span>Serial: open</span>
        </>
      )}
      {building && (
        <>
          <span className="sep">|</span>
          <span className="busy">Building…</span>
        </>
      )}
      <span className="flex-spacer" />
      <button
        className={`btn small status-toggle ${autoSave ? 'active' : ''}`}
        onClick={() => setAutoSave(!autoSave)}
        title="Toggle automatic saving while typing"
      >
        AutoSave: {autoSave ? 'on' : 'off'}
      </button>
      {statusMessage && <span className="status-msg">{statusMessage}</span>}
    </footer>
  )
}
