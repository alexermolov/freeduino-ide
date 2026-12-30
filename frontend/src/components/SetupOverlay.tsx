import { Loader2, Wrench } from 'lucide-react'
import { useStore } from '../store'

export default function SetupOverlay() {
  const setup = useStore((s) => s.setup)
  const installing = useStore((s) => s.installing)
  const progress = useStore((s) => s.setupProgress)
  const error = useStore((s) => s.errorMessage)
  const install = useStore((s) => s.installToolchain)

  if (setup?.ready) return null
  // Hide while the initial status is still loading.
  if (setup === null && !installing && !error) return null

  return (
    <div className="overlay">
      <div className="overlay-card">
        <h2>Setting up the toolchain</h2>
        <p>
          Freeduino IDE uses <code>arduino-cli</code> to compile and upload sketches. It was not
          found in the bundled binaries, in PATH, or in the application data folder.
        </p>
        <p>
          Put <code>arduino-cli</code> into the application <code>bin</code> folder, add it to PATH,
          or select a local executable below. The application never downloads anything from the
          internet.
        </p>
        {installing ? (
          <div className="progress">
            <Loader2 size={16} className="spin" />
            <div>
              {progress.length === 0
                ? 'Starting...'
                : progress.map((p, i) => <div key={i}>{p}</div>)}
            </div>
          </div>
        ) : (
          <button className="btn primary big" onClick={() => install()}>
            <Wrench size={16} /> Select arduino-cli executable
          </button>
        )}
        {error && <div className="overlay-error">{error}</div>}
      </div>
    </div>
  )
}
