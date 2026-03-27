import { useCallback, useEffect, useState } from 'react'
import { adminFetch } from './adminApi'

async function readErrorMessage(response, fallbackMessage) {
  const message = (await response.text()).trim()
  return message || fallbackMessage
}

function statusBadgeClass(status) {
  const styles = {
    completed: 'bg-green-100 text-green-800 dark:bg-green-900 dark:text-green-300',
    failed: 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-300',
    pending: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900 dark:text-yellow-300',
    translating: 'bg-blue-100 text-blue-800 dark:bg-blue-900 dark:text-blue-300',
    scraping: 'bg-purple-100 text-purple-800 dark:bg-purple-900 dark:text-purple-300',
  }

  return `inline-block px-2 py-0.5 rounded text-xs font-medium ${styles[status] || 'bg-stone-200 text-stone-700 dark:bg-stone-700 dark:text-stone-200'}`
}

export default function ChapterEditor({ chapterId, onBack = () => {} }) {
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [errorMessage, setErrorMessage] = useState('')
  const [successMessage, setSuccessMessage] = useState('')
  const [chapter, setChapter] = useState(null)
  const [title, setTitle] = useState('')
  const [rawContent, setRawContent] = useState('')
  const [translatedContent, setTranslatedContent] = useState('')

  const loadChapter = useCallback(async (signal) => {
    setLoading(true)
    setErrorMessage('')
    setSuccessMessage('')

    try {
      const response = await adminFetch(`/api/admin/chapters/${chapterId}`, { signal })
      if (!response.ok) {
        throw new Error(await readErrorMessage(response, 'Failed to load chapter'))
      }

      const payload = await response.json()
      if (signal.aborted) {
        return
      }

      setChapter(payload.chapter)
      setTitle(payload.chapter?.title || '')
      setRawContent(payload.raw_content || '')
      setTranslatedContent(payload.translated_content || '')
    } catch (error) {
      if (!signal.aborted) {
        setErrorMessage(error.message || 'Failed to load chapter')
      }
    } finally {
      if (!signal.aborted) {
        setLoading(false)
      }
    }
  }, [chapterId])

  useEffect(() => {
    const controller = new AbortController()
    loadChapter(controller.signal)

    return () => controller.abort()
  }, [loadChapter])

  const handleSave = async () => {
    const trimmedTitle = title.trim()
    const trimmedTranslatedContent = translatedContent.trim()

    if (!trimmedTranslatedContent) {
      setSuccessMessage('')
      setErrorMessage('Translated content cannot be empty.')
      return
    }

    setSaving(true)
    setErrorMessage('')
    setSuccessMessage('')

    try {
      const response = await adminFetch(`/api/admin/chapters/${chapterId}`, {
        method: 'PUT',
        body: JSON.stringify({
          title: trimmedTitle,
          translated_content: trimmedTranslatedContent,
        }),
      })

      if (!response.ok) {
        throw new Error(await readErrorMessage(response, 'Failed to save chapter'))
      }

      setTitle(trimmedTitle)
      setTranslatedContent(trimmedTranslatedContent)
      setChapter((currentChapter) => (
        currentChapter
          ? { ...currentChapter, title: trimmedTitle || null, status: 'completed', error_log: null }
          : currentChapter
      ))
      setSuccessMessage('Chapter saved.')
    } catch (error) {
      setErrorMessage(error.message || 'Failed to save chapter')
    } finally {
      setSaving(false)
    }
  }

  const inputClassName = 'w-full px-3 py-2 border border-stone-300 dark:border-stone-600 rounded bg-white dark:bg-stone-700 text-stone-900 dark:text-stone-100 focus:outline-none focus:ring-2 focus:ring-blue-500'

  if (loading) {
    return <p className="text-sm text-stone-500">Loading chapter editor…</p>
  }

  if (!chapter) {
    return (
      <div className="space-y-4">
        {errorMessage && <p className="text-sm text-red-600 dark:text-red-400">{errorMessage}</p>}
        <button
          onClick={onBack}
          className="px-4 py-2 rounded border border-stone-300 dark:border-stone-600 text-sm cursor-pointer transition-colors hover:bg-stone-100 dark:hover:bg-stone-800"
        >
          Back
        </button>
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
        <div className="space-y-2">
          <p className="text-sm text-stone-500 dark:text-stone-400">
            Novel chapter editor
          </p>
          <h2 className="text-xl font-semibold">
            Chapter {chapter.chapter_number}
          </h2>
          <div className="flex flex-wrap items-center gap-3 text-sm text-stone-500 dark:text-stone-400">
            <span className={statusBadgeClass(chapter.status)}>{chapter.status}</span>
            <span>Novel ID: {chapter.novel_id}</span>
          </div>
          {chapter.error_log && (
            <p className="text-sm text-red-600 dark:text-red-400">
              Previous error: {chapter.error_log}
            </p>
          )}
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            onClick={onBack}
            className="px-4 py-2 rounded border border-stone-300 dark:border-stone-600 text-sm cursor-pointer transition-colors hover:bg-stone-100 dark:hover:bg-stone-800"
          >
            Cancel
          </button>
          <button
            onClick={handleSave}
            disabled={saving}
            className="px-4 py-2 rounded bg-blue-600 hover:bg-blue-700 disabled:opacity-50 text-sm text-white cursor-pointer transition-colors"
          >
            {saving ? 'Saving…' : 'Save'}
          </button>
        </div>
      </div>

      {successMessage && (
        <p className="text-sm text-emerald-600 dark:text-emerald-400">{successMessage}</p>
      )}
      {errorMessage && (
        <p className="text-sm text-red-600 dark:text-red-400">{errorMessage}</p>
      )}

      <div className="grid grid-cols-1 gap-6 xl:grid-cols-2">
        <section className="space-y-2 xl:col-span-2">
          <label htmlFor="chapter-editor-title" className="block text-sm font-medium">
            Translated Title
          </label>
          <input
            id="chapter-editor-title"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            className={inputClassName}
            placeholder="Chapter title"
          />
        </section>

        <section className="space-y-2">
          <label htmlFor="chapter-editor-raw-content" className="block text-sm font-medium">
            Raw Content
          </label>
          <textarea
            id="chapter-editor-raw-content"
            value={rawContent}
            readOnly
            rows={22}
            className={`${inputClassName} font-mono text-sm resize-y`}
          />
        </section>

        <section className="space-y-2">
          <label htmlFor="chapter-editor-translated-content" className="block text-sm font-medium">
            Translated Content
          </label>
          <textarea
            id="chapter-editor-translated-content"
            value={translatedContent}
            onChange={(event) => setTranslatedContent(event.target.value)}
            rows={22}
            className={`${inputClassName} font-serif resize-y`}
          />
        </section>
      </div>
    </div>
  )
}
