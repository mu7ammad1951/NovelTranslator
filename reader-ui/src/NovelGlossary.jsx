import { useState, useEffect, useCallback } from 'react'
import { adminFetch } from './adminApi'
function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function renderHighlightedText(text, term) {
  if (!term) {
    return text
  }

  const safePattern = new RegExp(`(${escapeRegExp(term)})`, 'gi')
  const parts = text.split(safePattern)

  return parts.map((part, i) =>
    part.toLowerCase() === term.toLowerCase()
      ? <mark key={i} className="bg-yellow-200 text-stone-900 px-1 rounded">{part}</mark>
      : <span key={i}>{part}</span>
  )
}

export default function NovelGlossary() {
  const [novels, setNovels] = useState([])
  const [selectedId, setSelectedId] = useState(() => localStorage.getItem('adminNovelId') || null)
  const [items, setItems] = useState([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(null)
  
  // Occurrences Modal State
  const [showModal, setShowModal] = useState(false)
  const [modalData, setModalData] = useState(null)
  const [occurrences, setOccurrences] = useState([])
  const [loadingOccurrences, setLoadingOccurrences] = useState(false)
  const [selectedChunks, setSelectedChunks] = useState(new Set())
  const [updateAll, setUpdateAll] = useState(false)

  const fetchNovels = useCallback(() => {
    fetch('/api/novels')
      .then(r => r.json())
      .then((data) => setNovels(data || []))
      .catch(() => {})
  }, [])

  const handleSelectNovel = useCallback((id) => {
    setSelectedId(id)
    localStorage.setItem('adminNovelId', id)
  }, [])

  const fetchGlossary = useCallback(async (novelId) => {
    if (!novelId) return
    setLoading(true)
    setError(null)
    try {
      const res = await adminFetch(`/api/admin/novels/${novelId}/glossary`)
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      setItems(await res.json() || [])
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchNovels()
  }, [fetchNovels])

  useEffect(() => {
    if (!selectedId && novels.length > 0) {
      handleSelectNovel(novels[0].id)
    }
  }, [handleSelectNovel, novels, selectedId])

  useEffect(() => {
    if (selectedId) {
      fetchGlossary(selectedId)
    }
  }, [fetchGlossary, selectedId])

  const handleAction = async (id, status, translatedTerm, notes, oldTranslatedTerm) => {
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
        alert(`Error: ${await res.text()}`)
        return
      }
      
      // Update local state
      setItems(prev => prev.map(item => item.id === id ? { ...item, translated_term: translatedTerm, notes, status } : item).filter(item => item.status === 'approved'))

      // If translation changed, prompt for replacement
      if (oldTranslatedTerm !== translatedTerm && oldTranslatedTerm.trim() !== '') {
        const wantsToReplace = confirm(`Term updated successfully.\n\nDo you want to find and replace existing occurrences of "${oldTranslatedTerm}" with "${translatedTerm}" in the translated chapters?`)
        if (wantsToReplace) {
          openReplaceModal(oldTranslatedTerm, translatedTerm)
        }
      } else {
        alert('Term updated successfully.')
      }
      
    } catch (err) {
      alert(`Network error: ${err.message}`)
    }
  }

  const openReplaceModal = async (oldTerm, newTerm) => {
    setModalData({ oldTerm, newTerm })
    setShowModal(true)
    setLoadingOccurrences(true)
    setOccurrences([])
    setSelectedChunks(new Set())
    setUpdateAll(false)

    try {
      const res = await adminFetch(`/api/admin/novels/${selectedId}/search?query=${encodeURIComponent(oldTerm)}`)
      if (res.ok) {
        setOccurrences(await res.json() || [])
      }
    } catch {
      // Ignore
    } finally {
      setLoadingOccurrences(false)
    }
  }

  const handleApplyReplace = async () => {
    if (!updateAll && selectedChunks.size === 0) {
      alert("Please select at least one occurrence, or choose 'Update All Matches'.")
      return
    }

    try {
      const res = await adminFetch(`/api/admin/novels/${selectedId}/replace`, {
        method: 'POST',
        body: JSON.stringify({
          search_term: modalData.oldTerm,
          replace_term: modalData.newTerm,
          chunk_ids: Array.from(selectedChunks),
          update_all: updateAll
        })
      })
      
      if (!res.ok) {
        alert(`Error replacing text: ${await res.text()}`)
        return
      }

      const data = await res.json()
      alert(`Successfully updated ${data.updated_count} chunks!`)
      setShowModal(false)
    } catch (err) {
      alert(`Network error: ${err.message}`)
    }
  }

  return (
    <div className="space-y-6 relative">
      <h2 className="text-lg font-semibold">Approved Glossary & Replace</h2>

      {/* Novel selector */}
      <div className="flex flex-wrap gap-2">
        {novels.map(n => (
          <button key={n.id} onClick={() => handleSelectNovel(n.id)}
            className={`px-3 py-1.5 text-sm rounded border cursor-pointer transition-colors
              ${selectedId === n.id
                ? 'bg-blue-600 text-white border-blue-600'
                : 'border-stone-300 dark:border-stone-600 hover:bg-stone-100 dark:hover:bg-stone-700'}`}>
            {n.title_english}
          </button>
        ))}
      </div>

      {loading && <p className="text-stone-500">Loading glossary…</p>}
      {error && <p className="text-red-500">Failed to load: {error}</p>}
      
      {!loading && !error && items.length === 0 && (
        <p className="text-stone-500 text-sm">No approved glossary terms found for this novel.</p>
      )}

      {!loading && !error && items.length > 0 && (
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
      )}

      {/* Occurrences Replace Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/60 backdrop-blur-sm">
          <div className="bg-white dark:bg-stone-800 rounded-lg shadow-xl w-full max-w-4xl max-h-[90vh] flex flex-col">
            <div className="p-4 border-b border-stone-200 dark:border-stone-700 flex justify-between items-center">
              <h3 className="text-lg font-semibold">Apply Changes to Translated Chapters</h3>
              <button onClick={() => setShowModal(false)} className="text-stone-500 hover:text-stone-700 px-2 cursor-pointer font-bold">&times;</button>
            </div>
            
            <div className="p-4 bg-stone-50 dark:bg-stone-900 border-b border-stone-200 dark:border-stone-700 text-sm">
              <p>Find: <strong className="text-red-600 dark:text-red-400">{modalData.oldTerm}</strong></p>
              <p>Replace with: <strong className="text-emerald-600 dark:text-emerald-400">{modalData.newTerm}</strong></p>
            </div>

            <div className="flex-1 overflow-y-auto p-4 space-y-4">
              {loadingOccurrences ? (
                <p className="text-center text-stone-500">Searching chunks...</p>
              ) : occurrences.length === 0 ? (
                <p className="text-center text-stone-500">No occurrences found for "{modalData.oldTerm}".</p>
              ) : (
                <div className="space-y-2">
                  <div className="flex items-center gap-2 mb-4 bg-blue-50 dark:bg-blue-900/30 p-2 rounded border border-blue-200 dark:border-blue-800">
                    <input 
                      type="checkbox" 
                      id="updateAll" 
                      checked={updateAll} 
                      onChange={(e) => setUpdateAll(e.target.checked)}
                      className="w-4 h-4 cursor-pointer"
                    />
                    <label htmlFor="updateAll" className="text-sm font-medium cursor-pointer flex-1">
                      Update ALL matches across entire novel (ignores selection below)
                    </label>
                  </div>

                  <p className="text-xs font-semibold uppercase text-stone-500">Occurrences Found: {occurrences.length}</p>
                  
                  {occurrences.map((occ) => (
                    <label key={occ.id} className={`flex items-start gap-3 p-3 rounded border cursor-pointer transition-colors
                      ${selectedChunks.has(occ.id) || updateAll ? 'bg-indigo-50 dark:bg-indigo-900/20 border-indigo-200 dark:border-indigo-800' : 'bg-white dark:bg-stone-800 border-stone-200 dark:border-stone-700 hover:bg-stone-50 dark:hover:bg-stone-700'}`}>
                      <input 
                        type="checkbox" 
                        disabled={updateAll}
                        checked={selectedChunks.has(occ.id) || updateAll}
                        onChange={(e) => {
                          const newSet = new Set(selectedChunks);
                          if (e.target.checked) newSet.add(occ.id);
                          else newSet.delete(occ.id);
                          setSelectedChunks(newSet);
                        }}
                        className="mt-1 flex-shrink-0 cursor-pointer"
                      />
                      <div className="flex-1 min-w-0">
                        <div className="text-xs font-medium text-stone-500 mb-1">
                          Chapter {occ.chapter_number} • Chunk {occ.chunk_order}
                        </div>
                        <div className="text-sm">
                          {renderHighlightedText(occ.translated_text, modalData.oldTerm)}
                        </div>
                      </div>
                    </label>
                  ))}
                </div>
              )}
            </div>

            <div className="p-4 border-t border-stone-200 dark:border-stone-700 bg-stone-50 dark:bg-stone-800 flex justify-end gap-3">
              <button onClick={() => setShowModal(false)} className="px-4 py-2 text-sm text-stone-600 hover:text-stone-800 cursor-pointer">
                Cancel
              </button>
              <button 
                onClick={handleApplyReplace} 
                className="px-4 py-2 text-sm bg-blue-600 hover:bg-blue-700 text-white rounded cursor-pointer"
                disabled={occurrences.length === 0}
              >
                Apply Changes
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function GlossaryRow({ item, onAction }) {
  const [translation, setTranslation] = useState(item.translated_term || '')
  const [notes, setNotes] = useState(item.notes || '')
  const [loading, setLoading] = useState(false)
  const isChanged = translation !== item.translated_term || notes !== item.notes

  const handleClick = async (status) => {
    setLoading(true)
    await onAction(item.id, status, translation, notes, item.translated_term)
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
          disabled={loading || (!isChanged)}
          className={`px-3 py-1 text-sm font-medium text-white
                     rounded transition-colors mr-2 cursor-pointer
                     ${isChanged ? 'bg-blue-600 hover:bg-blue-700' : 'bg-stone-400 cursor-not-allowed'}`}
        >
          Save Edits
        </button>
        <button
          onClick={() => handleClick('rejected')}
          disabled={loading}
          className="px-3 py-1 text-sm font-medium bg-red-600 hover:bg-red-700 text-white
                     rounded transition-colors disabled:opacity-50 cursor-pointer"
          title="Reject this term to remove it from approved list"
        >
          Remove
        </button>
      </td>
    </tr>
  )
}
