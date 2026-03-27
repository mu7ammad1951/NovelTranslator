import { useContext, useState } from 'react'
import { adminFetch } from './adminApi'
import { AuthContext } from './context/auth-context'

export default function AddNovel() {
  const { user } = useContext(AuthContext)
  const isAdmin = user?.role === 'admin'
  const [titleChinese, setTitleChinese] = useState('')
  const [titleEnglish, setTitleEnglish] = useState('')
  const [sourceUrl, setSourceUrl] = useState('')
  const [novelId, setNovelId] = useState(null)
  const [msg, setMsg] = useState('')
  const [error, setError] = useState('')

  // Chapter rows
  const [chapters, setChapters] = useState([{ chapter_number: 1, source_url: '', title: '' }])
  const [chapterMsg, setChapterMsg] = useState('')

  // Auto-Import
  const [tocUrl, setTocUrl] = useState('')
  const [linkSelector, setLinkSelector] = useState('a[href^="/read/"]')
  const [isImporting, setIsImporting] = useState(false)

  const createNovel = async (e) => {
    e.preventDefault()
    setError(''); setMsg('')
    try {
      const res = await adminFetch('/api/admin/novels', {
        method: 'POST',
        body: JSON.stringify({ title_chinese: titleChinese, title_english: titleEnglish, source_url: sourceUrl }),
      })
      if (!res.ok) { setError(await res.text()); return }
      const data = await res.json()
      setNovelId(data.id)
      setMsg(`Novel created — ID: ${data.id}`)
    } catch { setError('Network error') }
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
      const res = await adminFetch(`/api/admin/novels/${novelId}/chapters`, {
        method: 'POST',
        body: JSON.stringify({ chapters: valid }),
      })
      if (!res.ok) { setChapterMsg(await res.text()); return }
      const data = await res.json()
      setChapterMsg(`Inserted: ${data.inserted}, Skipped: ${data.skipped}`)
    } catch { setChapterMsg('Network error') }
  }

  const runAutoImport = async () => {
    setIsImporting(true)
    try {
      const res = await adminFetch(`/api/admin/novels/${novelId}/auto-import`, {
        method: 'POST',
        body: JSON.stringify({ toc_url: tocUrl, link_selector: linkSelector }),
      })
      
      if (!res.ok) {
        const errText = await res.text()
        alert("Error: " + errText)
      } else {
        const data = await res.json()
        alert(`Successfully inserted ${data.inserted} new chapters out of ${data.total_found} found.`)
      }
    } catch (err) {
      alert("Network error: " + err.message)
    } finally {
      setIsImporting(false)
    }
  }

  const inputCls = `w-full px-3 py-2 border border-stone-300 dark:border-stone-600 rounded
    bg-white dark:bg-stone-700 text-stone-900 dark:text-stone-100
    focus:outline-none focus:ring-2 focus:ring-blue-500`

  if (!isAdmin) {
    return (
      <div className="text-sm text-stone-500 dark:text-stone-400">
        Novel creation is available to admins only.
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <h2 className="text-lg font-semibold">Add Novel</h2>

      <form onSubmit={createNovel} className="space-y-4 max-w-xl">
        <div>
          <label className="block text-sm font-medium text-stone-600 dark:text-stone-400 mb-1">Chinese Title</label>
          <input value={titleChinese} onChange={e => setTitleChinese(e.target.value)} className={inputCls} required />
        </div>
        <div>
          <label className="block text-sm font-medium text-stone-600 dark:text-stone-400 mb-1">English Title</label>
          <input value={titleEnglish} onChange={e => setTitleEnglish(e.target.value)} className={inputCls} required />
        </div>
        <div>
          <label className="block text-sm font-medium text-stone-600 dark:text-stone-400 mb-1">Source URL</label>
          <input value={sourceUrl} onChange={e => setSourceUrl(e.target.value)} className={inputCls} required />
        </div>
        <button type="submit" className="px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white rounded transition-colors cursor-pointer">
          Create Novel
        </button>
        {msg && <p className="text-green-600 dark:text-green-400 text-sm">{msg}</p>}
        {error && <p className="text-red-600 dark:text-red-400 text-sm">{error}</p>}
      </form>

      {novelId && (
        <div className="border-t border-stone-200 dark:border-stone-700 pt-6">
          <h3 className="text-md font-semibold mb-3">Add Chapters</h3>
          <div className="space-y-2">
            {chapters.map((ch, i) => (
              <div key={i} className="flex gap-2 items-center">
                <input type="number" step="any" value={ch.chapter_number} onChange={e => updateRow(i, 'chapter_number', e.target.value)}
                  className={`${inputCls} w-20`} placeholder="#" />
                <input value={ch.title} onChange={e => updateRow(i, 'title', e.target.value)}
                  className={`${inputCls} w-40`} placeholder="Title (opt)" />
                <input value={ch.source_url} onChange={e => updateRow(i, 'source_url', e.target.value)}
                  className={`${inputCls} flex-1`} placeholder="Chapter source URL" />
                <button onClick={() => removeRow(i)} className="text-red-500 hover:text-red-700 cursor-pointer text-lg px-2">×</button>
              </div>
            ))}
          </div>
          <div className="flex gap-3 mt-3">
            <button onClick={addRow} className="px-3 py-1 border border-stone-300 dark:border-stone-600 rounded text-sm hover:bg-stone-100 dark:hover:bg-stone-700 cursor-pointer transition-colors">
              + Add Row
            </button>
            <button onClick={submitChapters} className="px-4 py-1 bg-blue-600 hover:bg-blue-700 text-white rounded text-sm cursor-pointer transition-colors">
              Submit Chapters
            </button>
          </div>
          {chapterMsg && <p className="text-sm mt-2 text-stone-600 dark:text-stone-400">{chapterMsg}</p>}

          <div className="border-t border-stone-200 dark:border-stone-700 pt-6 mt-6">
            <h3 className="text-md font-semibold mb-3">Auto-Import from Table of Contents</h3>
            <div className="space-y-4 max-w-xl">
              <div>
                <label className="block text-sm font-medium text-stone-600 dark:text-stone-400 mb-1">TOC URL</label>
                <input value={tocUrl} onChange={e => setTocUrl(e.target.value)} className={inputCls} placeholder="https://example.com/novel/toc" />
              </div>
              <div>
                <label className="block text-sm font-medium text-stone-600 dark:text-stone-400 mb-1">Link Selector</label>
                <input value={linkSelector} onChange={e => setLinkSelector(e.target.value)} className={inputCls} />
              </div>
              <button 
                onClick={runAutoImport} 
                disabled={isImporting || !tocUrl} 
                className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white rounded transition-colors cursor-pointer disabled:opacity-50"
              >
                {isImporting ? 'Importing...' : 'Auto-Import Chapters'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
