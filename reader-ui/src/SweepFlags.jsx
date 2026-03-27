import { useState, useEffect } from 'react'
import { adminFetch } from './adminApi'

export default function SweepFlags() {
  const [flags, setFlags] = useState(null)
  const [error, setError] = useState(null)
  const [page, setPage] = useState(1)
  const limit = 50

  useEffect(() => {
    const fetchFlags = () => {
      adminFetch(`/api/admin/sweeps/open?page=${page}&limit=${limit}`)
        .then(res => {
          if (!res.ok) throw new Error(`HTTP ${res.status}`)
          return res.json()
        })
        .then(data => setFlags(data || []))
        .catch(err => setError(err.message))
    }

    fetchFlags()
    const interval = setInterval(() => {
      fetchFlags()
    }, 10000)
    return () => clearInterval(interval)
  }, [page])

  const handleResolve = async (id) => {
    try {
      const res = await adminFetch(`/api/admin/sweeps/${id}/resolve`, { method: 'PUT' })
      if (!res.ok) {
        const text = await res.text()
        alert(`Error: ${text}`)
        return
      }
      setFlags(prev => prev.filter(f => f.id !== id))
    } catch (err) {
      alert(`Network error: ${err.message}`)
    }
  }

  const handleRetranslate = async (chapterId) => {
    if (!chapterId.trim()) {
      alert('Enter a chapter ID first')
      return
    }
    try {
      const res = await adminFetch(`/api/admin/chapters/${chapterId.trim()}/retranslate`, {
        method: 'POST',
      })
      if (!res.ok) {
        const text = await res.text()
        alert(`Error: ${text}`)
        return
      }
      alert('Chapter queued for retranslation')
    } catch (err) {
      alert(`Network error: ${err.message}`)
    }
  }

  if (error) return <p className="text-red-600 dark:text-red-400">Failed to load: {error}</p>
  if (!flags) return <p className="text-stone-500">Loading sweep flags…</p>
  if (flags.length === 0) {
    return (
      <div className="text-center py-12 text-stone-500 dark:text-stone-400">
        <p className="text-lg">No open sweep flags.</p>
        <p className="text-sm mt-1">All consistency issues have been resolved.</p>
      </div>
    )
  }

  return (
    <div>
      <h2 className="text-xl font-semibold mb-4 text-stone-800 dark:text-stone-200">
        Open Sweep Flags
        <span className="text-sm font-normal text-stone-500 ml-2">({flags.length})</span>
      </h2>

      <div className="space-y-4">
        {flags.map(flag => (
          <SweepCard key={flag.id} flag={flag} onResolve={handleResolve} onRetranslate={handleRetranslate} />
        ))}
      </div>

      {/* Pagination Controls */}
      <div className="flex justify-between items-center mt-6">
        <button
          onClick={() => setPage(page => Math.max(1, page - 1))}
          disabled={page === 1}
          className="px-4 py-2 text-sm font-medium bg-stone-200 dark:bg-stone-700 hover:bg-stone-300 dark:hover:bg-stone-600 text-stone-800 dark:text-stone-200 rounded disabled:opacity-50"
        >
          Previous
        </button>
        <span className="text-sm text-stone-600 dark:text-stone-400">
          Page {page}
        </span>
        <button
          onClick={() => setPage(page => page + 1)}
          disabled={flags.length < limit}
          className="px-4 py-2 text-sm font-medium bg-stone-200 dark:bg-stone-700 hover:bg-stone-300 dark:hover:bg-stone-600 text-stone-800 dark:text-stone-200 rounded disabled:opacity-50"
        >
          Next
        </button>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Sweep flag card
// ---------------------------------------------------------------------------

function parseIssueDescription(raw) {
  try {
    const parsed = JSON.parse(raw)
    return {
      context: parsed.source_context || null,
      description: parsed.description || raw,
    }
  } catch {
    return { context: null, description: raw }
  }
}

function SweepCard({ flag, onResolve, onRetranslate }) {
  const [loading, setLoading] = useState(false)
  const [chapterId, setChapterId] = useState('')
  const { context, description } = parseIssueDescription(flag.issue_description)

  const handleResolve = async () => {
    setLoading(true)
    await onResolve(flag.id)
    setLoading(false)
  }

  return (
    <div className="border border-stone-200 dark:border-stone-700 rounded-lg bg-white dark:bg-stone-800 p-5">
      {/* Issue description */}
      <p className="text-stone-900 dark:text-stone-100 text-sm leading-relaxed mb-3">
        {description}
      </p>

      {/* Source context quote */}
      {context && (
        <blockquote className="border-l-4 border-amber-400 dark:border-amber-600 bg-amber-50 dark:bg-amber-900/20
                               px-4 py-2 text-sm text-stone-700 dark:text-stone-300 italic mb-4 rounded-r">
          {context}
        </blockquote>
      )}

      {/* Metadata */}
      <p className="text-xs text-stone-400 dark:text-stone-500 mb-4">
        Novel: <span className="font-mono">{flag.novel_id}</span>
      </p>

      {/* Actions */}
      <div className="flex flex-wrap items-center gap-3">
        <button
          onClick={handleResolve}
          disabled={loading}
          className="px-4 py-2 text-sm font-medium bg-blue-600 hover:bg-blue-700 text-white
                     rounded transition-colors disabled:opacity-50 cursor-pointer"
        >
          Mark as Resolved
        </button>

        <div className="flex items-center gap-2">
          <input
            type="text"
            value={chapterId}
            onChange={(e) => setChapterId(e.target.value)}
            placeholder="Chapter ID"
            className="px-2 py-1.5 text-sm border border-stone-300 dark:border-stone-600 rounded
                       bg-white dark:bg-stone-700 text-stone-900 dark:text-stone-100
                       focus:outline-none focus:ring-1 focus:ring-blue-500 w-48 font-mono"
          />
          <button
            onClick={() => onRetranslate(chapterId)}
            className="px-3 py-1.5 text-sm font-medium bg-amber-600 hover:bg-amber-700 text-white
                       rounded transition-colors cursor-pointer"
          >
            Retranslate
          </button>
        </div>
      </div>
    </div>
  )
}
