import { CheckCircle2, Upload, Square, RefreshCw, Terminal, Cpu, Usb, Wrench, Loader2 } from 'lucide-react'
import { useStore } from '../store'

export default function Toolbar() {
  const setup = useStore((s) => s.setup)
  const boards = useStore((s) => s.boards)
  const ports = useStore((s) => s.ports)
  const programmers = useStore((s) => s.programmers)
  const fqbn = useStore((s) => s.fqbn)
  const port = useStore((s) => s.port)
  const programmer = useStore((s) => s.programmer)
  const building = useStore((s) => s.building)
  const activeSketch = useStore((s) => s.activeSketch)
  const serialOpen = useStore((s) => s.serialOpen)
  const setFqbn = useStore((s) => s.setFqbn)
  const setPort = useStore((s) => s.setPort)
  const setProgrammer = useStore((s) => s.setProgrammer)
  const compile = useStore((s) => s.compile)
  const upload = useStore((s) => s.upload)
  const cancelBuild = useStore((s) => s.cancelBuild)
  const refreshBuildTargets = useStore((s) => s.refreshBuildTargets)
  const setBottomTab = useStore((s) => s.setBottomTab)

  const ready = !!setup?.ready
  const canVerify = ready && !building && !!activeSketch
  const canUpload = ready && !building && !!activeSketch && !!port

  return (
    <header className="toolbar">
      <div className="brand">
        <span className="brand-mark">∞</span>
        <span className="brand-name">Freeduino</span>
      </div>

      <div className="toolbar-group">
        <button
          className="btn toolbar-btn"
          disabled={!canVerify}
          onClick={() => compile()}
          title="Verify / Compile"
        >
          {building ? <Loader2 size={16} className="spin" /> : <CheckCircle2 size={16} />}
          <span>Verify</span>
        </button>
        <button
          className="btn toolbar-btn primary"
          disabled={!canUpload}
          onClick={() => upload()}
          title="Upload to board"
        >
          <Upload size={16} />
          <span>Upload</span>
        </button>
        {building && (
          <button className="btn toolbar-btn danger" onClick={() => cancelBuild()} title="Cancel">
            <Square size={14} />
            <span>Cancel</span>
          </button>
        )}
      </div>

      <div className="toolbar-group">
        <label className="select-label" title="Board">
          <Cpu size={15} />
          <select value={fqbn} onChange={(e) => setFqbn(e.target.value)} disabled={!boards.length}>
            {!boards.length && <option value="">No boards</option>}
            {boards.map((b) => (
              <option key={b.fqbn} value={b.fqbn}>
                {b.name} — {b.fqbn}
              </option>
            ))}
          </select>
        </label>
        <label className="select-label" title="Port">
          <Usb size={15} />
          <select value={port} onChange={(e) => setPort(e.target.value)} disabled={!ports.length}>
            {!ports.length && <option value="">No ports</option>}
            {ports.map((p) => (
              <option key={p.address} value={p.address}>
                {p.address}
                {p.boards && p.boards[0] ? ` · ${p.boards[0].name}` : ''}
              </option>
            ))}
          </select>
        </label>
        <label className="select-label" title="Programmer (used when uploading with a programmer)">
          <Wrench size={15} />
          <select
            value={programmer}
            onChange={(e) => setProgrammer(e.target.value)}
            disabled={!programmers.length}
          >
            <option value="">No programmer</option>
            {programmers.map((p) => (
              <option key={p.platform ? `${p.platform}:${p.id}` : p.id} value={p.id}>
                {p.name} — {p.id}
              </option>
            ))}
          </select>
        </label>
        <button
          className="icon-btn"
          onClick={() => refreshBuildTargets()}
          title="Refresh boards and ports"
        >
          <RefreshCw size={15} />
        </button>
      </div>

      <div className="toolbar-spacer" />

      <button
        className={`btn toolbar-btn ${serialOpen ? 'active' : ''}`}
        onClick={() => setBottomTab('serial')}
        title="Serial Monitor"
      >
        <Terminal size={16} />
        <span>Serial</span>
      </button>
    </header>
  )
}
