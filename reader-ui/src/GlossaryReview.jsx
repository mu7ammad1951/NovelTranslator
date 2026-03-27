import { useState, useEffect, useCallback } from 'react'
import { adminFetch } from './adminApi'

export default function GlossaryReview() {
  const [items, setItems] = useState(null)
  const [error, setError] = useState(null)
  const [page, setPage] = useState(1)
  const limit = 50

  const fetchItems = useCallback(() => {
    adminFetch(`/api/admin/glossary/pending?page=${page}&limit=${limit}`)
      .then(res => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        return res.json()
      })
      .then(data => setItems(data || []))
      .catch(err => setError(err.message))
  }, [page])

  useEffect(() => { 
    fetchItems()
    const interval = setInterval(() => {
      fetchItems()
    }, 10000)
    return () => clearInterval(interval)
  }, [fetchItems])

  const handleAction = async (id, status, translatedTerm, notes) => {
    try {
      const res = await adminFetch(`/api/admin/glossary/${id}`, {
        method: 'PUT',
        body: JSON.stringify({
          translated_term: translatedTerm,
          notes: notes,
          status: status,
        }),
      })
      if (!res.ok) {
        const text = await res.text()
        alert(`Error: ${text}`)
        return
      }
      // Optimistically remove the row
      setItems(prev => prev.filter(item => item.id !== id))
    } catch (err) {
      alert(`Network error: ${err.message}`)
    }
  }

  if (error) return <p className="text-red-600 dark:text-red-400">Failed to load: {error}</p>
  if (!items) return <p className="text-stone-500">Loading glossary…</p>
  if (items.length === 0) {
    return (
      <div className="text-center py-12 text-stone-500 dark:text-stone-400">
        <p className="text-lg">No pending glossary terms.</p>
        <p className="text-sm mt-1">All terms have been reviewed.</p>
      </div>
    )
  }

  return (
    <div>
      <h2 className="text-xl font-semibold mb-4 text-stone-800 dark:text-stone-200">
        Pending Glossary Review
        <span className="text-sm font-normal text-stone-500 ml-2">({items.length} items)</span>
      </h2>

      <div className="overflow-x-auto border border-stone-200 dark:border-stone-700 rounded-lg">
        <table className="w-full text-sm">
          <thead className="bg-stone-100 dark:bg-stone-800 border-b border-stone-200 dark:border-stone-700">
            <tr>
              <th className="text-left px-4 py-3 font-medium text-stone-600 dark:text-stone-400">Source Term</th>
              <th className="text-left px-4 py-3 font-medium text-stone-600 dark:text-stone-400">Translation</th>
              <th className="text-left px-4 py-3 font-medium text-stone-600 dark:text-stone-400">Notes</th>
              <th className="text-right px-4 py-3 font-medium text-stone-600 dark:text-stone-400">Actions</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-stone-200 dark:divide-stone-700">
            {items.map(item => (
              <GlossaryRow key={item.id} item={item} onAction={handleAction} />
            ))}
          </tbody>
        </table>
      </div>
      
      {/* Pagination Controls */}
      <div className="flex justify-between items-center mt-4">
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
          disabled={items.length < limit}
          className="px-4 py-2 text-sm font-medium bg-stone-200 dark:bg-stone-700 hover:bg-stone-300 dark:hover:bg-stone-600 text-stone-800 dark:text-stone-200 rounded disabled:opacity-50"
        >
          Next
        </button>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Editable row
// ---------------------------------------------------------------------------

function GlossaryRow({ item, onAction }) {
  const [translation, setTranslation] = useState(item.translated_term || '')
  const [notes, setNotes] = useState(item.notes || '')
  const [loading, setLoading] = useState(false)

  const handleClick = async (status) => {
    setLoading(true)
    await onAction(item.id, status, translation, notes)
    setLoading(false)
  }

  return (
    <tr className="hover:bg-stone-50 dark:hover:bg-stone-800/50 transition-colors">
      <td className="px-4 py-3 font-medium text-stone-900 dark:text-stone-100 whitespace-nowrap">
        {item.source_term}
      </td>
      <td className="px-4 py-3">
        <input
          type="text"
          value={translation}
          onChange={(e) => setTranslation(e.target.value)}
          className="w-full px-2 py-1 border border-stone-300 dark:border-stone-600 rounded
                     bg-white dark:bg-stone-700 text-stone-900 dark:text-stone-100
                     focus:outline-none focus:ring-1 focus:ring-blue-500 text-sm"
        />
      </td>
      <td className="px-4 py-3">
        <input
          type="text"
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          placeholder="Add notes…"
          className="w-full px-2 py-1 border border-stone-300 dark:border-stone-600 rounded
                     bg-white dark:bg-stone-700 text-stone-900 dark:text-stone-100
                     focus:outline-none focus:ring-1 focus:ring-blue-500 text-sm"
        />
      </td>
      <td className="px-4 py-3 text-right whitespace-nowrap">
        <button
          onClick={() => handleClick('approved')}
          disabled={loading}
          className="px-3 py-1 text-sm font-medium bg-green-600 hover:bg-green-700 text-white
                     rounded transition-colors mr-2 disabled:opacity-50 cursor-pointer"
        >
          Approve
        </button>
        <button
          onClick={() => handleClick('rejected')}
          disabled={loading}
          className="px-3 py-1 text-sm font-medium bg-red-600 hover:bg-red-700 text-white
                     rounded transition-colors disabled:opacity-50 cursor-pointer"
        >
          Reject
        </button>
      </td>
    </tr>
  )
}
