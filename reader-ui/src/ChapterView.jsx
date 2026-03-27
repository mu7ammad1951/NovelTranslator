import { useState, useEffect } from 'react'
import { useParams, Link } from 'react-router-dom'
import ReactMarkdown from 'react-markdown'

// ---------------------------------------------------------------------------
// localStorage helpers
// ---------------------------------------------------------------------------

function getFontSize() {
  try {
    const s = parseInt(localStorage.getItem('fontSize'), 10)
    return isNaN(s) ? 18 : Math.max(14, Math.min(28, s))
  } catch {
    return 18
  }
}

function withoutNode({ node, ...props }) {
  void node
  return props
}

function CodeBlock(props) {
  const className = [props.className, 'mb-6 overflow-x-auto whitespace-pre-wrap break-words rounded-lg bg-stone-100 dark:bg-stone-800 px-4 py-3 text-sm leading-relaxed']
    .filter(Boolean)
    .join(' ')
  return (
    <pre
      {...withoutNode({ ...props, className })}
    />
  )
}

function Code(props) {
  const className = [props.className, 'font-mono whitespace-pre-wrap break-words']
    .filter(Boolean)
    .join(' ')

  return (
    <code
      {...withoutNode({ ...props, className })}
    />
  )
}

function saveReadingHistory(novelId, chapterId) {
  try {
    const h = JSON.parse(localStorage.getItem('readingHistory') || '{}')
    h[novelId] = chapterId
    localStorage.setItem('readingHistory', JSON.stringify(h))
  } catch { /* ignore */ }
}

// ---------------------------------------------------------------------------
// Navigation bar (rendered at top and bottom)
// ---------------------------------------------------------------------------

function NavBar({ prevId, nextId, novelId }) {
  return (
    <div className="flex items-center justify-between gap-2 py-4">
      {prevId ? (
        <Link
          to={`/chapters/${prevId}`}
          className="text-sm font-medium text-blue-700 dark:text-blue-400 hover:underline"
        >
          ← Previous
        </Link>
      ) : (
        <span className="text-sm text-stone-300 dark:text-stone-600">← Previous</span>
      )}

      {novelId ? (
        <Link
          to={`/novels/${novelId}`}
          className="text-sm font-medium text-stone-600 dark:text-stone-400 hover:underline"
        >
          Contents
        </Link>
      ) : (
        <span className="text-sm text-stone-400">Contents</span>
      )}

      {nextId ? (
        <Link
          to={`/chapters/${nextId}`}
          className="text-sm font-medium text-blue-700 dark:text-blue-400 hover:underline"
        >
          Next →
        </Link>
      ) : (
        <span className="text-sm text-stone-300 dark:text-stone-600">Next →</span>
      )}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Sticky settings bar
// ---------------------------------------------------------------------------

function SettingsBar({ dark, setDark, fontSize, setFontSize }) {
  const adjust = delta => {
    setFontSize(prev => {
      const next = Math.max(14, Math.min(28, prev + delta))
      localStorage.setItem('fontSize', next)
      return next
    })
  }

  return (
    <div className="sticky top-0 z-10 bg-stone-50/90 dark:bg-stone-900/90 backdrop-blur border-b border-stone-200 dark:border-stone-700">
      <div className="max-w-3xl mx-auto px-4 py-2 flex items-center justify-end gap-3">
        <button
          onClick={() => adjust(-2)}
          className="text-sm px-2 py-1 rounded border border-stone-300 dark:border-stone-600
                     text-stone-600 dark:text-stone-400 hover:bg-stone-100 dark:hover:bg-stone-800
                     cursor-pointer transition-colors"
          aria-label="Decrease font size"
        >
          A−
        </button>
        <span className="text-xs text-stone-400 dark:text-stone-500 w-8 text-center tabular-nums">
          {fontSize}
        </span>
        <button
          onClick={() => adjust(2)}
          className="text-sm px-2 py-1 rounded border border-stone-300 dark:border-stone-600
                     text-stone-600 dark:text-stone-400 hover:bg-stone-100 dark:hover:bg-stone-800
                     cursor-pointer transition-colors"
          aria-label="Increase font size"
        >
          A+
        </button>
        <div className="w-px h-5 bg-stone-300 dark:bg-stone-600" />
        <button
          onClick={() => setDark(d => !d)}
          className="text-sm px-2 py-1 rounded border border-stone-300 dark:border-stone-600
                     text-stone-600 dark:text-stone-400 hover:bg-stone-100 dark:hover:bg-stone-800
                     cursor-pointer transition-colors"
          aria-label="Toggle dark mode"
        >
          {dark ? '☀' : '☾'}
        </button>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Chapter Reader
// ---------------------------------------------------------------------------

export default function ChapterView({ dark, setDark }) {
  const { id } = useParams()
  const [{ data, error, loadedId }, setRequestState] = useState({
    data: null,
    error: null,
    loadedId: null,
  })
  const [fontSize, setFontSize] = useState(getFontSize)

  useEffect(() => {
    let cancelled = false
    window.scrollTo(0, 0)

    fetch(`/api/chapters/${id}`)
      .then(res => {
        if (!res.ok) throw new Error(res.status === 404 ? 'Chapter not found' : `HTTP ${res.status}`)
        return res.json()
      })
      .then(d => {
        if (cancelled) return
        if (d.novel_id) saveReadingHistory(d.novel_id, id)
        setRequestState({ data: d, error: null, loadedId: id })
      })
      .catch(err => {
        if (!cancelled) {
          setRequestState({ data: null, error: err.message, loadedId: id })
        }
      })

    return () => {
      cancelled = true
    }
  }, [id])
  if (loadedId !== id) return <p className="text-stone-500 text-center mt-16">Loading…</p>

  if (error) return <p className="text-red-600 dark:text-red-400 text-center mt-16">{error}</p>

  return (
    <>
      <SettingsBar dark={dark} setDark={setDark} fontSize={fontSize} setFontSize={setFontSize} />

      <div className="max-w-3xl mx-auto px-4 sm:px-8 py-6">
        {/* Chapter heading */}
        <h1 className="text-2xl font-bold text-stone-900 dark:text-stone-100 mb-2">
          Chapter {data.chapter.chapter_number}
        </h1>
        {data.chapter.title && (
          <p className="text-lg text-stone-500 dark:text-stone-400 mb-6">{data.chapter.title}</p>
        )}

        {/* Top navigation */}
        <NavBar prevId={data.prev_chapter_id} nextId={data.next_chapter_id} novelId={data.novel_id} />

        <hr className="border-stone-200 dark:border-stone-700 mb-8" />

        {/* Chapter content */}
        <article
          className="font-serif text-stone-800 dark:text-stone-200 leading-relaxed"
          style={{ fontSize: `${fontSize}px`, lineHeight: 1.8 }}
        >
          {!data.content ? (
            <p className="text-stone-400 italic">No content available.</p>
          ) : (
            <ReactMarkdown
              components={{
                p: (props) => <p className="mb-6" {...withoutNode(props)} />,
                h1: (props) => <h1 className="text-2xl font-bold mt-8 mb-4" {...withoutNode(props)} />,
                h2: (props) => <h2 className="text-xl font-bold mt-8 mb-4" {...withoutNode(props)} />,
                h3: (props) => <h3 className="text-lg font-bold mt-6 mb-3" {...withoutNode(props)} />,
                ul: (props) => <ul className="list-disc pl-6 mb-6 space-y-2" {...withoutNode(props)} />,
                ol: (props) => <ol className="list-decimal pl-6 mb-6 space-y-2" {...withoutNode(props)} />,
                li: (props) => <li {...withoutNode(props)} />,
                blockquote: (props) => <blockquote className="border-l-4 border-stone-300 dark:border-stone-600 pl-4 italic my-6 text-stone-600 dark:text-stone-400" {...withoutNode(props)} />,
                strong: (props) => <strong className="font-semibold text-stone-900 dark:text-stone-100" {...withoutNode(props)} />,
                em: (props) => <em className="italic" {...withoutNode(props)} />,
                pre: (props) => <CodeBlock {...props} />,
                code: (props) => <Code {...props} />,
              }}
            >
              {data.content}
            </ReactMarkdown>
          )}
        </article>

        <hr className="border-stone-200 dark:border-stone-700 mt-8" />

        {/* Bottom navigation */}
        <NavBar prevId={data.prev_chapter_id} nextId={data.next_chapter_id} novelId={data.novel_id} />
      </div>
    </>
  )
}
