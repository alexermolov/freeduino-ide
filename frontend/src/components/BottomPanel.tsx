import { useEffect, useRef, useState } from 'react'
import { ChevronDown, ChevronUp, Eraser, Plug, PlugZap, Send } from 'lucide-react'
import { useStore } from '../store'

const BAUD_RATES = [
  300, 1200, 2400, 4800, 9600, 19200, 38400, 57600, 74880, 115200, 230400, 250000,
  500000, 1000000,
]

export default function BottomPanel() {
  const bottomOpen = useStore((s) => s.bottomOpen)
  const bottomTab = useStore((s) => s.bottomTab)
  const setBottomTab = useStore((s) => s.setBottomTab)
  const setBottomOpen = useStore((s) => s.setBottomOpen)
  const building = useStore((s) => s.building)
  const consoleLines = useStore((s) => s.console)
  const clearConsole = useStore((s) => s.clearConsole)
  const cancelBuild = useStore((s) => s.cancelBuild)

  const serialOpen = useStore((s) => s.serialOpen)
  const serialPorts = useStore((s) => s.serialPorts)
  const serialPort = useStore((s) => s.serialPort)
  const serialBaud = useStore((s) => s.serialBaud)
  const serialBuffer = useStore((s) => s.serialBuffer)
  const setSerialPort = useStore((s) => s.setSerialPort)
  const setSerialBaud = useStore((s) => s.setSerialBaud)
  const serialConnect = useStore((s) => s.serialConnect)
  const serialDisconnect = useStore((s) => s.serialDisconnect)
  const serialSend = useStore((s) => s.serialSend)
  const clearSerial = useStore((s) => s.clearSerial)
  const refreshSerialPorts = useStore((s) => s.refreshSerialPorts)

  const consoleRef = useRef<HTMLDivElement>(null)
  const serialRef = useRef<HTMLPreElement>(null)

  const [input, setInput] = useState('')
  const [lineEnding, setLineEnding] = useState('\n')

  useEffect(() => {
    if (consoleRef.current) consoleRef.current.scrollTop = consoleRef.current.scrollHeight
  }, [consoleLines])

  useEffect(() => {
    if (serialRef.current) serialRef.current.scrollTop = serialRef.current.scrollHeight
  }, [serialBuffer])

  const send = async () => {
    if (!input) return
    await serialSend(input + lineEnding)
    setInput('')
  }

  return (
    <section className={`bottom ${bottomOpen ? '' : 'collapsed'}`}>
      <div className="bottom-header">
        <button
          className={`bottom-tab ${bottomTab === 'output' ? 'active' : ''}`}
          onClick={() => setBottomTab('output')}
        >
          Output
        </button>
        <button
          className={`bottom-tab ${bottomTab === 'serial' ? 'active' : ''}`}
          onClick={() => setBottomTab('serial')}
        >
          Serial Monitor{serialOpen ? ' ●' : ''}
        </button>
        <div className="bottom-spacer" />
        {bottomTab === 'output' && (
          <>
            <button className="icon-btn" title="Clear output" onClick={() => clearConsole()}>
              <Eraser size={15} />
            </button>
            {building && (
              <button className="btn small danger" onClick={() => cancelBuild()}>
                Cancel
              </button>
            )}
          </>
        )}
        <button
          className="icon-btn"
          onClick={() => setBottomOpen(!bottomOpen)}
          title={bottomOpen ? 'Collapse' : 'Expand'}
        >
          {bottomOpen ? <ChevronDown size={16} /> : <ChevronUp size={16} />}
        </button>
      </div>

      {bottomOpen && bottomTab === 'output' && (
        <div className="console" ref={consoleRef}>
          {consoleLines.length === 0 && <div className="empty-note">No output yet.</div>}
          {consoleLines.map((l) => (
            <div key={l.id} className={`console-line ${l.stream}`}>
              {l.text}
            </div>
          ))}
        </div>
      )}

      {bottomOpen && bottomTab === 'serial' && (
        <div className="serial">
          <div className="serial-bar">
            <select
              value={serialPort}
              onChange={(e) => setSerialPort(e.target.value)}
              disabled={serialOpen}
            >
              {!serialPorts.length && <option value="">No ports</option>}
              {serialPorts.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </select>
            <select
              value={serialBaud}
              onChange={(e) => setSerialBaud(Number(e.target.value))}
              disabled={serialOpen}
            >
              {BAUD_RATES.map((b) => (
                <option key={b} value={b}>
                  {b} baud
                </option>
              ))}
            </select>
            <button
              className="icon-btn"
              title="Refresh ports"
              onClick={() => refreshSerialPorts()}
              disabled={serialOpen}
            >
              ↻
            </button>
            {serialOpen ? (
              <button className="btn small danger" onClick={() => serialDisconnect()}>
                <PlugZap size={14} /> Disconnect
              </button>
            ) : (
              <button className="btn small primary" onClick={() => serialConnect()}>
                <Plug size={14} /> Connect
              </button>
            )}
            <div className="bottom-spacer" />
            <button className="icon-btn" title="Clear" onClick={() => clearSerial()}>
              <Eraser size={15} />
            </button>
          </div>
          <pre className="serial-output" ref={serialRef}>
            {serialBuffer}
          </pre>
          <div className="serial-input">
            <input
              placeholder="Send to board..."
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') send()
              }}
            />
            <select value={lineEnding} onChange={(e) => setLineEnding(e.target.value)}>
              <option value={'\n'}>Newline</option>
              <option value={'\r\n'}>CRLF</option>
              <option value={''}>None</option>
            </select>
            <button className="btn small primary" onClick={() => send()}>
              <Send size={14} /> Send
            </button>
          </div>
        </div>
      )}
    </section>
  )
}
