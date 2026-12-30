import { BookOpen, Bug, Cpu, FolderOpen } from 'lucide-react'
import { useStore } from '../store'
import Explorer from './Explorer'
import BoardsPanel from './BoardsPanel'
import LibrariesPanel from './LibrariesPanel'
import DebugPanel from './DebugPanel'

export default function Sidebar() {
  const view = useStore((s) => s.sidebarView)
  const setView = useStore((s) => s.setSidebarView)

  return (
    <aside className="sidebar">
      <nav className="rail">
        <button
          className={view === 'explorer' ? 'active' : ''}
          title="Sketchbook"
          onClick={() => setView('explorer')}
        >
          <FolderOpen size={20} />
        </button>
        <button
          className={view === 'boards' ? 'active' : ''}
          title="Boards Manager"
          onClick={() => setView('boards')}
        >
          <Cpu size={20} />
        </button>
        <button
          className={view === 'libraries' ? 'active' : ''}
          title="Library Manager"
          onClick={() => setView('libraries')}
        >
          <BookOpen size={20} />
        </button>
        <button
          className={view === 'debug' ? 'active' : ''}
          title="Debugger"
          onClick={() => setView('debug')}
        >
          <Bug size={20} />
        </button>
      </nav>
      <div className="sidebar-panel">
        {view === 'explorer' && <Explorer />}
        {view === 'boards' && <BoardsPanel />}
        {view === 'libraries' && <LibrariesPanel />}
        {view === 'debug' && <DebugPanel />}
      </div>
    </aside>
  )
}
