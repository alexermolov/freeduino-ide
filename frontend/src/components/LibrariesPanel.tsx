import { useEffect, useState } from 'react'
import { Download, Trash2 } from 'lucide-react'
import * as API from '../api'
import { useStore } from '../store'
import SearchRow from './SearchRow'

export default function LibrariesPanel() {
  const libraries = useStore((s) => s.libraries)
  const searchLibraries = useStore((s) => s.searchLibraries)
  const loadLibraries = useStore((s) => s.loadLibraries)
  const runToolchainAction = useStore((s) => s.runToolchainAction)
  const building = useStore((s) => s.building)
  const [query, setQuery] = useState('')

  useEffect(() => {
    loadLibraries()
  }, [loadLibraries])

  const reload = async () => {
    if (query.trim()) await searchLibraries(query)
    else await loadLibraries()
  }

  const doSearch = async () => {
    await searchLibraries(query)
  }

  const install = async (name: string) => {
    await runToolchainAction(() => API.InstallLibrary(name), `Install library ${name}`)
    await reload()
  }
  const uninstall = async (name: string) => {
    await runToolchainAction(() => API.UninstallLibrary(name), `Uninstall library ${name}`)
    await reload()
  }

  return (
    <div className="panel">
      <div className="panel-header">
        <span>Library Manager</span>
      </div>
      <SearchRow
        value={query}
        placeholder="Search libraries..."
        onChange={setQuery}
        onSearch={doSearch}
      />
      <div className="list">
        {libraries.length === 0 && <div className="empty-note">No libraries found.</div>}
        {libraries.map((l) => (
          <div key={l.name + (l.version ?? '')} className="list-item">
            <div className="list-main">
              <div className="list-title">{l.name}</div>
              <div className="list-sub">
                {l.installed ? `installed ${l.installedVersion ?? ''}` : l.version ?? ''}
                {l.author ? ` · ${l.author}` : ''}
              </div>
              {l.sentence && <div className="list-desc">{l.sentence}</div>}
            </div>
            <div className="list-actions">
              {l.installed ? (
                <button
                  className="icon-btn"
                  title="Uninstall"
                  disabled={building}
                  onClick={() => uninstall(l.name)}
                >
                  <Trash2 size={14} />
                </button>
              ) : (
                <button
                  className="icon-btn accent"
                  title="Install"
                  disabled={building}
                  onClick={() => install(l.name)}
                >
                  <Download size={14} />
                </button>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
