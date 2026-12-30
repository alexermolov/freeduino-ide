import { useEffect, useState } from 'react'
import { Download, RefreshCw, Search, Trash2 } from 'lucide-react'
import * as API from '../api'
import { useStore } from '../store'

export default function BoardsPanel() {
  const cores = useStore((s) => s.cores)
  const searchCores = useStore((s) => s.searchCores)
  const loadCores = useStore((s) => s.loadCores)
  const runToolchainAction = useStore((s) => s.runToolchainAction)
  const building = useStore((s) => s.building)
  const [query, setQuery] = useState('')

  useEffect(() => {
    loadCores()
  }, [loadCores])

  const reload = async () => {
    if (query.trim()) await searchCores(query)
    else await loadCores()
  }

  const doSearch = async () => {
    await searchCores(query)
  }

  const install = async (id: string) => {
    await runToolchainAction(() => API.InstallCore(id), `Install core ${id}`)
    await reload()
  }
  const update = async (id: string) => {
    await runToolchainAction(() => API.UpdateCore(id), `Update core ${id}`)
    await reload()
  }
  const remove = async (id: string) => {
    await runToolchainAction(() => API.RemoveCore(id), `Remove core ${id}`)
    await reload()
  }
  const updateIndex = async () => {
    await runToolchainAction(() => API.UpdateCoreIndex(), 'Update core index')
    await reload()
  }

  return (
    <div className="panel">
      <div className="panel-header">
        <span>Boards Manager</span>
        <button className="icon-btn" title="Update index" onClick={updateIndex} disabled={building}>
          <RefreshCw size={15} />
        </button>
      </div>
      <div className="search-row">
        <Search size={14} />
        <input
          placeholder="Search cores..."
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') doSearch()
          }}
        />
        <button className="btn small" onClick={doSearch}>
          Find
        </button>
      </div>
      <div className="list">
        {cores.length === 0 && <div className="empty-note">No cores found.</div>}
        {cores.map((c) => (
          <div key={c.id} className="list-item">
            <div className="list-main">
              <div className="list-title">{c.name || c.id}</div>
              <div className="list-sub">
                {c.id} · {c.installed ? `installed ${c.installedVersion}` : 'not installed'}
                {c.latestVersion && c.latestVersion !== c.installedVersion
                  ? ` · latest ${c.latestVersion}`
                  : ''}
              </div>
            </div>
            <div className="list-actions">
              {c.installed ? (
                <>
                  {c.latestVersion && c.latestVersion !== c.installedVersion && (
                    <button
                      className="icon-btn"
                      title="Update"
                      disabled={building}
                      onClick={() => update(c.id)}
                    >
                      <Download size={14} />
                    </button>
                  )}
                  <button
                    className="icon-btn"
                    title="Remove"
                    disabled={building}
                    onClick={() => remove(c.id)}
                  >
                    <Trash2 size={14} />
                  </button>
                </>
              ) : (
                <button
                  className="icon-btn accent"
                  title="Install"
                  disabled={building}
                  onClick={() => install(c.id)}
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
