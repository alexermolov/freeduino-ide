import { useState } from 'react'
import {
  ChevronDown,
  ChevronRight,
  FileCode2,
  FileText,
  FolderOpen,
  Plus,
  Trash2,
  X,
} from 'lucide-react'
import { useStore } from '../store'

export default function Explorer() {
  const sketches = useStore((s) => s.sketches)
  const activeSketch = useStore((s) => s.activeSketch)
  const expandedSketch = useStore((s) => s.expandedSketch)
  const activePath = useStore((s) => s.activePath)
  const openSketch = useStore((s) => s.openSketch)
  const setExpandedSketch = useStore((s) => s.setExpandedSketch)
  const openFile = useStore((s) => s.openFile)
  const createSketch = useStore((s) => s.createSketch)
  const newFile = useStore((s) => s.newFile)
  const deleteFile = useStore((s) => s.deleteFile)
  const deleteSketch = useStore((s) => s.deleteSketch)

  const [creating, setCreating] = useState(false)
  const [sketchName, setSketchName] = useState('')
  const [fileName, setFileName] = useState('')

  const submitSketch = async () => {
    const n = sketchName.trim()
    if (!n) return
    await createSketch(n)
    setSketchName('')
    setCreating(false)
  }

  const submitFile = async () => {
    if (!activeSketch) return
    let n = fileName.trim()
    if (!n) return
    if (!n.includes('.')) n += '.h'
    await newFile(`${activeSketch.name}/${n}`)
    setFileName('')
  }

  return (
    <div className="panel">
      <div className="panel-header">
        <span>Sketchbook</span>
        <button className="icon-btn" onClick={() => setCreating((v) => !v)} title="New sketch">
          <Plus size={16} />
        </button>
      </div>

      {creating && (
        <div className="inline-form">
          <input
            autoFocus
            placeholder="Sketch name"
            value={sketchName}
            onChange={(e) => setSketchName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') submitSketch()
              if (e.key === 'Escape') setCreating(false)
            }}
          />
          <button className="btn small primary" onClick={() => submitSketch()}>
            Create
          </button>
        </div>
      )}

      <div className="tree">
        {sketches.length === 0 && <div className="empty-note">No sketches yet. Create one with +.</div>}
        {sketches.map((s) => {
          const isActive = activeSketch?.name === s.name
          const isExpanded = expandedSketch === s.name
          return (
            <div key={s.name} className="tree-group">
              <div className={`tree-row ${isActive ? 'active' : ''}`}>
                <span
                  className="tree-caret"
                  role="button"
                  title={isExpanded ? 'Collapse' : 'Expand'}
                  onClick={(e) => {
                    e.stopPropagation()
                    // File lists are only available for the active sketch, so
                    // expanding an inactive sketch first opens it.
                    if (!isActive) {
                      void openSketch(s.name)
                      return
                    }
                    setExpandedSketch(isExpanded ? null : s.name)
                  }}
                >
                  {isExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                </span>
                <FolderOpen size={15} className="row-icon" />
                <span className="row-label" onClick={() => openSketch(s.name)}>
                  {s.name}
                </span>
                <button
                  className="row-action"
                  title="Delete sketch"
                  onClick={() => deleteSketch(s.name)}
                >
                  <Trash2 size={13} />
                </button>
              </div>
              {isExpanded && isActive && activeSketch && (
                <div className="tree-children">
                  {activeSketch.files.map((f) => {
                    const active = activePath === f.path
                    const relName = f.path.split('/').slice(1).join('/')
                    return (
                      <div key={f.path} className={`tree-row child ${active ? 'active' : ''}`}>
                        {f.ext === 'ino' || f.ext === 'cpp' || f.ext === 'h' || f.ext === 'hpp' ? (
                          <FileCode2 size={14} className="row-icon" />
                        ) : (
                          <FileText size={14} className="row-icon" />
                        )}
                        <span className="row-label" onClick={() => openFile(f.path)}>
                          {relName}
                        </span>
                        <button
                          className="row-action"
                          title="Delete file"
                          onClick={() => deleteFile(f.path)}
                        >
                          <X size={13} />
                        </button>
                      </div>
                    )
                  })}
                  <div className="inline-form compact">
                    <input
                      placeholder="new_file.h"
                      value={fileName}
                      onChange={(e) => setFileName(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter') submitFile()
                      }}
                    />
                    <button className="btn small" onClick={() => submitFile()}>
                      Add
                    </button>
                  </div>
                </div>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}
