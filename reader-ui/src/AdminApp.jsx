import { useContext, useEffect, useState } from 'react'
import { matchPath, useLocation, useNavigate } from 'react-router-dom'
import GlossaryReview from './GlossaryReview'
import SweepFlags from './SweepFlags'
import AddNovel from './AddNovel'
import NovelStatus from './NovelStatus'
import NovelGlossary from './NovelGlossary'
import ChapterEditor from './ChapterEditor'
import SystemPrompt from './SystemPrompt'
import SystemControl from './SystemControl'
import UserManagement from './UserManagement'
import { AuthContext } from './context/auth-context'

// ---------------------------------------------------------------------------
// Login screen
// ---------------------------------------------------------------------------

// Old LoginScreen removed, we use Login.jsx now

// ---------------------------------------------------------------------------
// Admin app shell
// ---------------------------------------------------------------------------

export default function AdminApp() {
  const { user, logout } = useContext(AuthContext)
  const [view, setView] = useState(() => localStorage.getItem('adminView') || 'status')
  const location = useLocation()
  const navigate = useNavigate()
  const isAdmin = user?.role === 'admin'
  const activeView = !isAdmin && (view === 'addnovel' || view === 'users') ? 'status' : view
  const chapterEditorMatch = matchPath('/admin/chapters/:id/edit', location.pathname)
  const chapterId = chapterEditorMatch?.params?.id || null
  const navView = chapterId ? 'status' : activeView

  // Persist view to localStorage when it changes
  useEffect(() => {
    localStorage.setItem('adminView', activeView)
  }, [activeView])

  const handleLogout = () => {
    logout()
  }
  const handleSelectView = (key) => {
    setView(key)
    if (location.pathname !== '/admin') {
      navigate('/admin')
    }
  }

  const navBtn = (label, key) => (
    <button
      onClick={() => handleSelectView(key)}
      className={`px-4 py-2 text-sm font-medium rounded transition-colors cursor-pointer
        ${navView === key
          ? 'bg-blue-600 text-white'
          : 'text-stone-600 dark:text-stone-400 hover:bg-stone-200 dark:hover:bg-stone-700'
        }`}
    >
      {label}
    </button>
  )

  return (
    <div className="min-h-screen bg-stone-50 dark:bg-stone-900 text-stone-900 dark:text-stone-100">
      {/* Top nav */}
      <header className="border-b border-stone-200 dark:border-stone-700 bg-white dark:bg-stone-800">
        <div className="max-w-6xl mx-auto px-4 py-3 flex items-center justify-between">
          <div className="flex items-center gap-4">
            <h1 className="text-lg font-semibold text-stone-800 dark:text-stone-200">
              Admin
            </h1>
            <nav className="flex gap-2 flex-wrap">
              {navBtn('Novel Status', 'status')}
              {navBtn('Pending Glossary', 'glossary')}
              {navBtn('Approved Glossary', 'approved_glossary')}
              {navBtn('Sweep Flags', 'sweeps')}
              {navBtn('System Prompt', 'prompt')}
              {isAdmin && navBtn('Add Novel', 'addnovel')}
              {isAdmin && navBtn('Users', 'users')}
            </nav>
          </div>
          <div className="flex items-center gap-4">
            {isAdmin && <SystemControl />}
            <button
              onClick={handleLogout}
              className="text-sm text-stone-500 hover:text-red-600 dark:hover:text-red-400 cursor-pointer transition-colors"
            >
              Logout
            </button>
          </div>
        </div>
      </header>

      {/* Content */}
      <main className="max-w-6xl mx-auto px-4 py-6">
        {chapterId ? (
          <ChapterEditor chapterId={chapterId} onBack={() => navigate('/admin')} />
        ) : (
          <>
            {activeView === 'addnovel' && isAdmin && <AddNovel />}
            {activeView === 'status' && <NovelStatus />}
            {activeView === 'glossary' && <GlossaryReview />}
            {activeView === 'approved_glossary' && <NovelGlossary />}
            {activeView === 'sweeps' && <SweepFlags />}
            {activeView === 'prompt' && <SystemPrompt />}
            {activeView === 'users' && isAdmin && <UserManagement />}
          </>
        )}
      </main>
    </div>
  )
}
