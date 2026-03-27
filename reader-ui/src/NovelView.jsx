import { useState, useEffect } from 'react'
import { useParams, Link } from 'react-router-dom'

function getReadingHistory() {
  try {
    return JSON.parse(localStorage.getItem('readingHistory') || '{}')
  } catch {
    return {}
  }
}

export default function NovelView() {
  const { id } = useParams()
  const [{ data, error, loadedId }, setViewState] = useState({
    data: null,
    error: null,
    loadedId: null,
  })
  const history = getReadingHistory()

  useEffect(() => {
    let cancelled = false
    fetch(`/api/novels/${id}`)
      .then(res => {
        if (!res.ok) throw new Error(res.status === 404 ? 'Novel not found' : `HTTP ${res.status}`)
        return res.json()
      })
      .then(nextData => {
        if (!cancelled) {
          setViewState({ data: nextData, error: null, loadedId: id })
        }
      })
      .catch(err => {
        if (!cancelled) {
          setViewState({ data: null, error: err.message, loadedId: id })
        }
      })

    return () => {
      cancelled = true
    }
  }, [id])
  if (loadedId !== id) return <p className="text-stone-500 text-center mt-16">Loading…</p>

  if (error) return <p className="text-red-600 dark:text-red-400 text-center mt-16">{error}</p>

  const { novel, chapters } = data

  return (
    <div className="max-w-2xl mx-auto">
      {/* Novel metadata */}
      <div className="mb-8">
        <h1 className="text-3xl font-bold text-stone-900 dark:text-stone-100">
          {novel.title_english}
        </h1>
        <p className="text-lg text-stone-500 dark:text-stone-400 mt-1">{novel.title_chinese}</p>
        <p className="text-sm text-stone-400 dark:text-stone-500 mt-2 capitalize">{novel.status}</p>
      </div>

      {/* Continue reading button */}
      {history[novel.id] && (
        <Link
          to={`/chapters/${history[novel.id]}`}
          className="inline-block mb-8 px-5 py-2.5 text-sm font-medium rounded
                     bg-emerald-700 text-white hover:bg-emerald-800
                     dark:bg-emerald-600 dark:hover:bg-emerald-700 transition-colors"
        >
          Continue Reading →
        </Link>
      )}

      {/* Chapter list */}
      {chapters.length === 0 ? (
        <p className="text-stone-500 dark:text-stone-400">No completed chapters yet.</p>
      ) : (
        <>
          <h2 className="text-lg font-semibold text-stone-700 dark:text-stone-300 mb-4">
            {chapters.length} Chapter{chapters.length !== 1 ? 's' : ''}
          </h2>
          <ul className="divide-y divide-stone-200 dark:divide-stone-700">
            {chapters.map(ch => (
              <li key={ch.id}>
                <Link
                  to={`/chapters/${ch.id}`}
                  className="block py-3 px-2 -mx-2 rounded hover:bg-stone-100 dark:hover:bg-stone-800 transition-colors"
                >
                  <span className="text-stone-900 dark:text-stone-100 font-medium">
                    Chapter {ch.chapter_number}
                  </span>
                  {ch.title && (
                    <span className="text-stone-500 dark:text-stone-400 ml-2">
                      — {ch.title}
                    </span>
                  )}
                </Link>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}
