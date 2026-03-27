import { useState, useEffect } from 'react'
import { adminFetch } from './adminApi'

export default function SystemPrompt() {
  const [prompt, setPrompt] = useState('')
  const [original, setOriginal] = useState('')
  const [loading, setLoading] = useState(true)
  const [msg, setMsg] = useState('')

  useEffect(() => {
    adminFetch('/api/admin/prompt')
      .then(r => r.json())
      .then(data => { setPrompt(data.prompt || ''); setOriginal(data.prompt || '') })
      .catch(() => setMsg('Failed to load prompt'))
      .finally(() => setLoading(false))
  }, [])

  const save = async () => {
    setMsg('')
    const res = await adminFetch('/api/admin/prompt', {
      method: 'PUT',
      body: JSON.stringify({ prompt }),
    })
    if (res.ok) {
      const data = await res.json()
      setOriginal(data.prompt)
      setMsg('Prompt saved')
    } else {
      setMsg(await res.text())
    }
  }

  const reset = () => { setPrompt(original); setMsg('') }
  const dirty = prompt !== original

  if (loading) return <p className="text-stone-500 text-sm">Loading prompt…</p>

  return (
    <div className="space-y-4">
      <h2 className="text-lg font-semibold">System Prompt</h2>
      <p className="text-sm text-stone-500">
        This prompt is sent to the LLM with every translation request. Changes apply immediately to new translations.
      </p>
      <textarea
        value={prompt}
        onChange={e => setPrompt(e.target.value)}
        rows={20}
        className="w-full px-4 py-3 border border-stone-300 dark:border-stone-600 rounded
          bg-white dark:bg-stone-800 text-stone-900 dark:text-stone-100
          font-mono text-sm leading-relaxed
          focus:outline-none focus:ring-2 focus:ring-blue-500 resize-y"
      />
      <div className="flex gap-3 items-center">
        <button onClick={save} disabled={!dirty}
          className={`px-4 py-2 rounded text-sm font-medium cursor-pointer transition-colors
            ${dirty ? 'bg-blue-600 hover:bg-blue-700 text-white' : 'bg-stone-200 text-stone-400 cursor-not-allowed'}`}>
          Save Prompt
        </button>
        {dirty && (
          <button onClick={reset}
            className="px-4 py-2 rounded text-sm border border-stone-300 dark:border-stone-600 hover:bg-stone-100 dark:hover:bg-stone-700 cursor-pointer transition-colors">
            Discard Changes
          </button>
        )}
        {msg && <span className="text-sm text-green-600 dark:text-green-400">{msg}</span>}
      </div>
    </div>
  )
}
