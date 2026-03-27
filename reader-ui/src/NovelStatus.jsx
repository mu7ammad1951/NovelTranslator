import { useState, useEffect, useContext, useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { adminFetch } from './adminApi'
import { AuthContext } from './context/auth-context'
function filenameFromDisposition(disposition) {
  if (!disposition) return null

  const utf8Match = disposition.match(/filename\*=UTF-8''([^;]+)/i)
  if (utf8Match) {
    try {
      return decodeURIComponent(utf8Match[1])
    } catch {
      return utf8Match[1]
    }
  }

  const quotedMatch = disposition.match(/filename="([^"]+)"/i)
  if (quotedMatch) return quotedMatch[1]

  const plainMatch = disposition.match(/filename=([^;]+)/i)
  if (plainMatch) return plainMatch[1].trim()

  return null
}

export default function NovelStatus() {
  const { user } = useContext(AuthContext)
  const isAdmin = user?.role === 'admin'
  const canEditChapters = user?.role === 'admin' || user?.role === 'editor'
  const navigate = useNavigate()
  const [novels, setNovels] = useState([])
  const [selectedId, setSelectedId] = useState(() => localStorage.getItem('adminNovelId') || null)
  const [status, setStatus] = useState(null)
  const [loading, setLoading] = useState(false)
  const [actionMsg, setActionMsg] = useState('')
  const [isExporting, setIsExporting] = useState(false)
  const [sweepDepth, setSweepDepth] = useState(5)

  // Chapter rows for Add Chapters feature
  const [chapters, setChapters] = useState([{ chapter_number: 1, source_url: '', title: '' }])
  const [chapterMsg, setChapterMsg] = useState('')

  // Auto-Import
  const [tocUrl, setTocUrl] = useState('')
  const [linkSelector, setLinkSelector] = useState('a[href^="/read/"]')
  const [isImporting, setIsImporting] = useState(false)

  const fetchStatus = useCallback(async (id, showLoading = true) => {
    if (showLoading) { setStatus(null); setLoading(true); setActionMsg('') }
    try {
      const res = await adminFetch(`/api/admin/novels/${id}/status`)
      if (res.ok) setStatus(await res.json())
    } catch { /* ignore */ }
    if (showLoading) setLoading(false)
  }, [])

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
      fetchStatus(selectedId, true)
    }
  }, [fetchStatus, selectedId])

  useEffect(() => {
    if (!selectedId) return undefined

    const interval = setInterval(() => {
      fetchStatus(selectedId, false)
    }, 5000)

    return () => clearInterval(interval)
  }, [fetchStatus, selectedId])

  const deleteNovel = async (id) => {
    if (!confirm('EXTREME WARNING: Are you sure you want to delete this novel, ALL of its chapters, ALL of its chunks, and ALL of its glossary terms? This cannot be undone.')) return
    setActionMsg('')
    const res = await adminFetch(`/api/admin/novels/${id}`, { method: 'DELETE' })
    if (res.ok) {
      setSelectedId(null)
      setStatus(null)
      fetchNovels()
      setActionMsg('Novel entirely deleted.')
    } else { setActionMsg('Failed to delete novel') }
  }

  const restartFailed = async () => {
    setActionMsg('')
    const res = await adminFetch(`/api/admin/novels/${selectedId}/restart`, { method: 'POST' })
    if (res.ok) {
      const data = await res.json()
      setActionMsg(`Restarted ${data.restarted_count} chapter(s)`)
      fetchStatus(selectedId, false)
    } else { setActionMsg('Failed to restart') }
  }

  const deleteChapter = async (chId) => {
    if (!confirm('Delete this chapter and all its chunks?')) return
    setActionMsg('')
    const res = await adminFetch(`/api/admin/chapters/${chId}`, { method: 'DELETE' })
    if (res.ok) {
      setActionMsg('Chapter deleted')
      fetchStatus(selectedId, false)
    } else { setActionMsg('Failed to delete chapter') }
  }

  const retranslate = async (chId) => {
    setActionMsg('')
    const res = await adminFetch(`/api/admin/chapters/${chId}/retranslate`, { method: 'POST' })
    if (res.ok) {
      setActionMsg('Chapter queued for retranslation')
      fetchStatus(selectedId, false)
    } else { setActionMsg('Failed to retranslate') }
  }

  const editChapter = (chId) => {
    navigate(`/admin/chapters/${chId}/edit`)
  }

  const runSweep = async () => {
    setActionMsg('')
    const res = await adminFetch(`/api/admin/novels/${selectedId}/sweep`, { 
      method: 'POST',
      body: JSON.stringify({ depth: Number(sweepDepth) })
    })
    if (res.ok) {
      setActionMsg('Background consistency sweep started')
      fetchStatus(selectedId, false)
    } else { setActionMsg('Failed to start sweep') }
  }

  const exportEPUB = async () => {
    if (!selectedId) return

    setActionMsg('')
    setIsExporting(true)

    try {
      const res = await adminFetch(`/api/admin/novels/${selectedId}/export/epub?include_glossary=true&include_title_page=true`)
      if (!res.ok) {
        const errorMsg = (await res.text()).trim()
        setActionMsg(errorMsg || 'Failed to export EPUB')
        return
      }

      const blob = await res.blob()
      const filename = filenameFromDisposition(res.headers.get('Content-Disposition')) || 'novel.epub'
      const downloadUrl = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = downloadUrl
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      URL.revokeObjectURL(downloadUrl)
    } catch {
      setActionMsg('Network error while exporting EPUB')
    } finally {
      setIsExporting(false)
    }
  }

  const countFor = (st) => {
    if (!status) return 0
    const found = status.status_counts?.find(c => c.status === st)
    return found ? found.count : 0
  }

  const toggleExtractGlossary = async () => {
    if (!status?.novel) return
    const newValue = !status.novel.extract_glossary
    setActionMsg('')
    const res = await adminFetch(`/api/admin/novels/${selectedId}/settings`, { 
      method: 'PATCH',
      body: JSON.stringify({ extract_glossary: newValue })
    })
    if (res.ok) {
      setActionMsg(`Glossary extraction turned ${newValue ? 'ON' : 'OFF'}`)
      fetchStatus(selectedId, false)
    } else { 
      setActionMsg('Failed to update settings') 
    }
  }

  const badgeCls = (st) => {
    const map = {
      completed: 'bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-300',
      failed: 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-300',
      pending: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-300',
      translating: 'bg-blue-100 text-blue-800 dark:bg-blue-900 dark:text-blue-300',
      scraping: 'bg-purple-100 text-purple-800 dark:bg-purple-900 dark:text-purple-300',
    }
    return `inline-block px-2 py-0.5 rounded text-xs font-medium ${map[st] || 'bg-stone-200 text-stone-700'}`
  }

  const addRow = () => {
    const next = chapters.length > 0 ? chapters[chapters.length - 1].chapter_number + 1 : 1
    setChapters([...chapters, { chapter_number: next, source_url: '', title: '' }])
  }

  const removeRow = (i) => setChapters(chapters.filter((_, idx) => idx !== i))

  const updateRow = (i, field, val) => {
    const updated = [...chapters]
    updated[i] = { ...updated[i], [field]: field === 'chapter_number' ? parseFloat(val) || 0 : val }
    setChapters(updated)
  }

  const submitChapters = async () => {
    setChapterMsg('')
    const valid = chapters.filter(c => c.source_url.trim())
    if (!valid.length) { setChapterMsg('No valid chapters to submit'); return }
    try {
      const res = await adminFetch(`/api/admin/novels/${selectedId}/chapters`, {
        method: 'POST',
        body: JSON.stringify({ chapters: valid }),
      })
      if (!res.ok) { setChapterMsg(await res.text()); return }
      const data = await res.json()
      setChapterMsg(`Inserted: ${data.inserted}, Skipped: ${data.skipped}`)
      setChapters([{ chapter_number: valid[valid.length - 1].chapter_number + 1, source_url: '', title: '' }])
      fetchStatus(selectedId, false)
    } catch { setChapterMsg('Network error') }
  }

  const runAutoImport = async () => {
    setIsImporting(true)
    try {
      const res = await adminFetch(`/api/admin/novels/${selectedId}/auto-import`, {
        method: 'POST',
        body: JSON.stringify({ toc_url: tocUrl, link_selector: linkSelector }),
      })
      if (!res.ok) { alert("Error: " + await res.text()) } 
      else {
        const data = await res.json()
        alert(`Successfully inserted ${data.inserted} new chapters out of ${data.total_found} found.`)
        fetchStatus(selectedId, false)
      }
    } catch (err) { alert("Network error: " + err.message)
    } finally { setIsImporting(false) }
  }

  const inputCls = `w-full px-3 py-2 border border-stone-300 dark:border-stone-600 rounded bg-white dark:bg-stone-700 text-stone-900 dark:text-stone-100 focus:outline-none focus:ring-2 focus:ring-blue-500`

  return (
    <div className="space-y-6">
      <h2 className="text-lg font-semibold">Novel Status</h2>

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
        {novels.length === 0 && <p className="text-stone-500 text-sm">No novels found</p>}
      </div>

      {loading && <p className="text-stone-500 text-sm">Loading…</p>}
      {actionMsg && <p className="text-sm text-blue-600 dark:text-blue-400">{actionMsg}</p>}

      {status && (
        <>
          {/* Status counters */}
          <div className="flex flex-wrap gap-3">
            {['pending', 'scraping', 'translating', 'completed', 'failed'].map(st => (
              <div key={st} className="bg-white dark:bg-stone-800 border border-stone-200 dark:border-stone-700 rounded px-4 py-2 text-center min-w-[100px]">
                <div className="text-2xl font-bold">{countFor(st)}</div>
                <div className={badgeCls(st)}>{st}</div>
              </div>
            ))}
            <div className="bg-white dark:bg-stone-800 border border-stone-200 dark:border-stone-700 rounded px-4 py-2 text-center min-w-[100px]">
              <div className="text-2xl font-bold">{status.total_chapters}</div>
              <div className="text-xs text-stone-500">total</div>
            </div>
          </div>

          {/* Meta counts */}
          <div className="flex gap-4 text-sm text-stone-500">
            <span>Pending glossary terms: <strong>{status.pending_glossary}</strong></span>
            <span>Open sweep flags: <strong>{status.open_sweeps}</strong></span>
          </div>

          {/* Actions */}
          <div className="flex flex-wrap items-center gap-4 border-b border-stone-200 dark:border-stone-700 pb-4">
            {canEditChapters && (
              <button
                onClick={exportEPUB}
                disabled={isExporting || !selectedId || countFor('completed') === 0}
                className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white rounded text-sm cursor-pointer transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
              >
                {isExporting ? 'Exporting...' : 'Export EPUB'}
              </button>
            )}
            {isAdmin && countFor('failed') > 0 && (
              <button onClick={restartFailed}
                className="px-4 py-2 bg-orange-600 hover:bg-orange-700 text-white rounded text-sm cursor-pointer transition-colors">
                Restart All Failed ({countFor('failed')})
              </button>
            )}
            {isAdmin && countFor('completed') > 0 && (
              <div className="flex items-center gap-2">
                <button onClick={runSweep}
                  className="px-4 py-2 bg-indigo-600 hover:bg-indigo-700 text-white rounded text-sm cursor-pointer transition-colors">
                  Run Consistency Sweep
                </button>
                <div className="flex items-center gap-1 text-sm text-stone-600 dark:text-stone-400">
                  <span className="text-xs">depth:</span>
                  <input 
                    type="number" 
                    min="1" 
                    max="50" 
                    value={sweepDepth}
                    onChange={(e) => setSweepDepth(e.target.value)}
                    className="w-16 px-2 py-1 text-sm border border-stone-300 dark:border-stone-600 rounded bg-white dark:bg-stone-700 focus:outline-none focus:ring-1 focus:ring-indigo-500"
                  />
                  <span className="text-xs">ch</span>
                </div>
              </div>
            )}
            
            {/* Settings Toggle */}
            {isAdmin && (
              <div className="flex items-center gap-2 ml-auto">
                <input 
                  type="checkbox" 
                  id="extractGlossary"
                  checked={status?.novel?.extract_glossary || false}
                  onChange={toggleExtractGlossary}
                  className="w-4 h-4 text-blue-600 bg-stone-100 border-stone-300 rounded cursor-pointer"
                />
                <label htmlFor="extractGlossary" className="text-sm font-medium text-stone-700 dark:text-stone-300 cursor-pointer select-none">
                  Extract Glossary Terms
                </label>
              </div>
            )}

            {isAdmin && (
              <button onClick={() => deleteNovel(selectedId)}
                className="px-4 py-2 bg-red-600 hover:bg-red-700 text-white rounded text-sm cursor-pointer transition-colors ml-4">
                Delete Entire Novel
              </button>
            )}
          </div>

          {/* Add Chapters UI Segment */}
          {isAdmin && (
            <div className="border-b border-stone-200 dark:border-stone-700 pb-6 mb-6">
              <div className="grid grid-cols-1 md:grid-cols-2 gap-8">
                {/* Manual Add Chapters */}
                <div>
                  <h3 className="text-md font-semibold mb-3">Add Chapters Manually</h3>
                  <div className="space-y-2 max-h-[300px] overflow-y-auto pr-2">
                    {chapters.map((ch, i) => (
                      <div key={i} className="flex gap-2 items-center">
                        <input type="number" step="any" value={ch.chapter_number} onChange={e => updateRow(i, 'chapter_number', e.target.value)}
                          className={`${inputCls} w-20 px-2 py-1 text-sm`} placeholder="#" />
                        <input value={ch.title} onChange={e => updateRow(i, 'title', e.target.value)}
                          className={`${inputCls} w-32 px-2 py-1 text-sm`} placeholder="Title (opt)" />
                        <input value={ch.source_url} onChange={e => updateRow(i, 'source_url', e.target.value)}
                          className={`${inputCls} flex-1 px-2 py-1 text-sm`} placeholder="Source URL" />
                        <button onClick={() => removeRow(i)} className="text-red-500 hover:text-red-700 cursor-pointer text-lg px-2">×</button>
                      </div>
                    ))}
                  </div>
                  <div className="flex gap-3 mt-3">
                    <button onClick={addRow} className="px-3 py-1 border border-stone-300 dark:border-stone-600 rounded text-sm hover:bg-stone-100 dark:hover:bg-stone-700 cursor-pointer transition-colors">
                      + Row
                    </button>
                    <button onClick={submitChapters} className="px-3 py-1 bg-blue-600 hover:bg-blue-700 text-white rounded text-sm cursor-pointer transition-colors">
                      Submit Updates
                    </button>
                  </div>
                  {chapterMsg && <p className="text-sm mt-2 text-stone-600 dark:text-stone-400">{chapterMsg}</p>}
                </div>

                {/* Auto Import Chapters */}
                <div>
                  <h3 className="text-md font-semibold mb-3 text-emerald-600 dark:text-emerald-400">Auto-Import TOC</h3>
                  <div className="space-y-3">
                    <div>
                      <label className="block text-xs font-medium text-stone-500 mb-1">TOC URL</label>
                      <input value={tocUrl} onChange={e => setTocUrl(e.target.value)} className={`${inputCls} py-1.5 text-sm`} placeholder="https://example.com/novel/toc" />
                    </div>
                    <div>
                      <label className="block text-xs font-medium text-stone-500 mb-1">Link Selector</label>
                      <input value={linkSelector} onChange={e => setLinkSelector(e.target.value)} className={`${inputCls} py-1.5 text-sm`} />
                    </div>
                    <button onClick={runAutoImport} disabled={isImporting || !tocUrl} 
                      className="w-full mt-2 px-4 py-1.5 bg-emerald-600 hover:bg-emerald-700 text-white rounded text-sm transition-colors cursor-pointer disabled:opacity-50">
                      {isImporting ? 'Importing & Parsing...' : 'Fire Auto-Import'}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          )}

          {/* Chapter table */}
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-stone-200 dark:border-stone-700 text-left text-stone-500">
                  <th className="py-2 pr-4">#</th>
                  <th className="py-2 pr-4">Title</th>
                  <th className="py-2 pr-4">Status</th>
                  <th className="py-2 pr-4">Error</th>
                  <th className="py-2">Actions</th>
                </tr>
              </thead>
              <tbody>
                {status.chapters?.map(ch => (
                  <tr key={ch.id} className="border-b border-stone-100 dark:border-stone-800">
                    <td className="py-2 pr-4 font-mono">{ch.chapter_number}</td>
                    <td className="py-2 pr-4">{ch.title || '—'}</td>
                    <td className="py-2 pr-4"><span className={badgeCls(ch.status)}>{ch.status}</span></td>
                    <td className="py-2 pr-4 max-w-xs truncate text-red-600 dark:text-red-400 text-xs" title={ch.error_log || ''}>
                      {ch.error_log || ''}
                    </td>
                    <td className="py-2 flex gap-2">
                      {canEditChapters && (
                        <button onClick={() => editChapter(ch.id)}
                          className="text-xs px-2 py-1 rounded border border-stone-400 text-stone-700 hover:bg-stone-50 dark:text-stone-200 dark:border-stone-500 dark:hover:bg-stone-800 cursor-pointer transition-colors">
                          Edit
                        </button>
                      )}
                      {ch.status === 'failed' && (
                        <button onClick={() => retranslate(ch.id)}
                          className="text-xs px-2 py-1 rounded bg-blue-600 hover:bg-blue-700 text-white cursor-pointer transition-colors">
                          Retry
                        </button>
                      )}
                      {ch.status === 'completed' && (
                        <button onClick={() => retranslate(ch.id)}
                          className="text-xs px-2 py-1 rounded border border-blue-600 text-blue-600 hover:bg-blue-50 dark:hover:bg-blue-900 cursor-pointer transition-colors">
                          Retranslate
                        </button>
                      )}
                      {isAdmin && (
                        <button onClick={() => deleteChapter(ch.id)}
                          className="text-xs px-2 py-1 rounded border border-red-400 text-red-600 hover:bg-red-50 dark:hover:bg-red-900 cursor-pointer transition-colors">
                          Delete
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  )
}
