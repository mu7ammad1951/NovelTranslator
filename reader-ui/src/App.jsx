import { useState, useEffect } from 'react'
import { BrowserRouter, Routes, Route, Link } from 'react-router-dom'
import NovelView from './NovelView'
import ChapterView from './ChapterView'
import AdminApp from './AdminApp'
import Login from './Login'
import { AuthProvider } from './context/AuthContext'
import { ProtectedRoute } from './components/ProtectedRoute'

// ---------------------------------------------------------------------------
// localStorage helpers
// ---------------------------------------------------------------------------

function getReadingHistory() {
  try {
    return JSON.parse(localStorage.getItem('readingHistory') || '{}')
  } catch {
    return {}
  }
}

function getDarkMode() {
  try {
    const stored = localStorage.getItem('darkMode')
    if (stored !== null) return stored === 'true'
    return window.matchMedia('(prefers-color-scheme: dark)').matches
  } catch {
    return false
  }
}

// ---------------------------------------------------------------------------
// Dark mode toggle button
// ---------------------------------------------------------------------------

function DarkToggle({ dark, setDark }) {
  return (
    <button
      onClick={() => setDark(d => !d)}
      className="text-sm px-2 py-1 rounded border border-stone-300 dark:border-stone-600
                 text-stone-600 dark:text-stone-400 hover:bg-stone-100 dark:hover:bg-stone-800
                 transition-colors cursor-pointer"
      aria-label="Toggle dark mode"
    >
      {dark ? '☀ Light' : '☾ Dark'}
    </button>
  )
}

// ---------------------------------------------------------------------------
// Home page — Novel Index
// ---------------------------------------------------------------------------

function Home() {
  const [novels, setNovels] = useState(null)
  const [error, setError] = useState(null)
  const history = getReadingHistory()

  useEffect(() => {
    fetch('/api/novels')
      .then(res => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        return res.json()
      })
      .then(setNovels)
      .catch(err => setError(err.message))
  }, [])

  if (error) return <p className="text-red-600 dark:text-red-400 text-center mt-16">Failed to load novels: {error}</p>
  if (!novels) return <p className="text-stone-500 text-center mt-16">Loading…</p>
  if (novels.length === 0) return <p className="text-stone-500 text-center mt-16">No novels found.</p>

  return (
    <div className="max-w-2xl mx-auto">
      <h2 className="text-2xl font-semibold mb-8 text-stone-800 dark:text-stone-200">Library</h2>

      <ul className="divide-y divide-stone-200 dark:divide-stone-700">
        {novels.map(novel => (
          <li key={novel.id} className="py-5">
            <div className="flex items-start justify-between gap-4">
              <div className="min-w-0">
                <Link
                  to={`/novels/${novel.id}`}
                  className="text-lg font-medium text-stone-900 dark:text-stone-100 hover:underline"
                >
                  {novel.title_english}
                </Link>
                <p className="text-sm text-stone-500 dark:text-stone-400 mt-0.5">{novel.title_chinese}</p>
                <p className="text-xs text-stone-400 dark:text-stone-500 mt-1 capitalize">{novel.status}</p>
              </div>

              <div className="flex flex-col items-end gap-2 shrink-0">
                <Link
                  to={`/novels/${novel.id}`}
                  className="text-sm text-blue-700 dark:text-blue-400 hover:underline"
                >
                  View →
                </Link>
                {history[novel.id] && (
                  <Link
                    to={`/chapters/${history[novel.id]}`}
                    className="text-sm font-medium text-emerald-700 dark:text-emerald-400 hover:underline"
                  >
                    Continue Reading →
                  </Link>
                )}
              </div>
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}

// ---------------------------------------------------------------------------
// App shell
// ---------------------------------------------------------------------------

export default function App() {
  const [dark, setDark] = useState(getDarkMode)

  // Sync dark class on <html>
  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
    localStorage.setItem('darkMode', dark)
  }, [dark])

  return (
    <AuthProvider>
      <BrowserRouter>
        <div className="min-h-screen bg-stone-50 dark:bg-stone-900 text-stone-900 dark:text-stone-100 transition-colors">
          {/* Header */}
          <header className="border-b border-stone-200 dark:border-stone-700">
            <div className="max-w-3xl mx-auto px-4 py-4 flex items-center justify-between">
              <Link to="/" className="text-xl font-semibold tracking-tight text-stone-800 dark:text-stone-200 hover:text-stone-600 dark:hover:text-stone-400 transition-colors">
                NovelTranslator
              </Link>
              <DarkToggle dark={dark} setDark={setDark} />
            </div>
          </header>

          {/* Content */}
          <main className="px-4 py-8">
            <Routes>
              <Route path="/" element={<Home />} />
              <Route path="/login" element={<Login />} />
              <Route path="/novels/:id" element={<NovelView />} />
              <Route path="/chapters/:id" element={<ChapterView dark={dark} setDark={setDark} />} />
              
              {/* Admin Routes wrapped in ProtectedRoute */}
              <Route 
                path="/admin/*" 
                element={
                  <ProtectedRoute>
                    <AdminApp />
                  </ProtectedRoute>
                } 
              />
            </Routes>
          </main>
        </div>
      </BrowserRouter>
    </AuthProvider>
  )
}
