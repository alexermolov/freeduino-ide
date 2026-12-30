import { X } from 'lucide-react'
import { useStore } from '../store'
import Editor from './Editor'

export default function EditorArea() {
  const tabs = useStore((s) => s.tabs)
  const activePath = useStore((s) => s.activePath)
  const fileContents = useStore((s) => s.fileContents)
  const openFile = useStore((s) => s.openFile)
  const closeTab = useStore((s) => s.closeTab)
  const updateContent = useStore((s) => s.updateContent)
  const jump = useStore((s) => s.jump)
  const clearJump = useStore((s) => s.clearJump)
  const navigateToDefinition = useStore((s) => s.navigateToDefinition)

  const content = activePath ? fileContents[activePath] : undefined
  const activeTab = tabs.find((t) => t.path === activePath)

  return (
    <main className="editor-area">
      {tabs.length > 0 && (
        <div className="tabs">
          {tabs.map((t) => (
            <div
              key={t.path}
              className={`tab ${t.path === activePath ? 'active' : ''}`}
              onClick={() => openFile(t.path)}
            >
              <span className="tab-name">{t.name}</span>
              {t.dirty && <span className="tab-dirty">●</span>}
              <button
                className="tab-close"
                onClick={(e) => {
                  e.stopPropagation()
                  closeTab(t.path)
                }}
              >
                <X size={13} />
              </button>
            </div>
          ))}
        </div>
      )}
      <div className="editor-wrap">
        {activePath && content !== undefined ? (
          <Editor
            key={activePath}
            initialValue={content}
            onChange={(v) => updateContent(activePath, v)}
            readOnly={!!activeTab?.external}
            jump={jump && jump.path === activePath ? jump : null}
            onJumpApplied={(token) => {
              if (jump?.token === token) clearJump()
            }}
            onNavigate={(target) => {
              void navigateToDefinition(target)
            }}
          />
        ) : (
          <div className="welcome">
            <h1>Freeduino IDE</h1>
            <p>Select a sketch in the Sketchbook, or create a new one, to start coding.</p>
            <ul>
              <li>
                <b>Verify</b> compiles the sketch with <code>arduino-cli</code>
              </li>
              <li>
                <b>Upload</b> flashes it to your board
              </li>
              <li>
                <b>Serial Monitor</b> talks to your sketch at runtime
              </li>
            </ul>
          </div>
        )}
      </div>
    </main>
  )
}
