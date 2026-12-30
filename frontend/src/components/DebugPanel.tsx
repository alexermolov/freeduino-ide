import { useEffect } from 'react'
import { Bug } from 'lucide-react'
import { useStore } from '../store'

export default function DebugPanel() {
  const debugInfo = useStore((s) => s.debugInfo)
  const loadDebugInfo = useStore((s) => s.loadDebugInfo)

  useEffect(() => {
    loadDebugInfo()
  }, [loadDebugInfo])

  return (
    <div className="panel">
      <div className="panel-header">
        <span>Debugger</span>
        <Bug size={15} />
      </div>
      <div className="panel-body">
        <p className="debug-msg">{debugInfo?.message ?? 'Debugger information is unavailable.'}</p>
        {debugInfo?.boards && debugInfo.boards.length > 0 && (
          <>
            <div className="debug-subtitle">Boards with hardware debug support</div>
            <ul className="debug-list">
              {debugInfo.boards.map((b) => (
                <li key={b}>
                  <code>{b}</code>
                </li>
              ))}
            </ul>
          </>
        )}
      </div>
    </div>
  )
}
