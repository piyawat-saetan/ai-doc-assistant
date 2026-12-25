import { useEffect, useRef, useState } from 'react'
import { Answer } from './Answer'
import { askStream, type ChatMessage, type DoneInfo, type Source } from './askStream'
import { initialLang, LANGS, saveLang, STRINGS, type Lang } from './i18n'
import { Suggestions } from './Suggestions'

// The GitHub Pages build has no server: demo answers are made in the browser.
const STATIC_DEMO = import.meta.env.VITE_STATIC_DEMO === 'true'

type Status = 'idle' | 'streaming'

export default function App() {
  const [lang, setLang] = useState<Lang>(initialLang)
  const [showExamples, setShowExamples] = useState(false)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [input, setInput] = useState('')
  const [status, setStatus] = useState<Status>('idle')
  const [error, setError] = useState<string | null>(null)
  const [lastUsage, setLastUsage] = useState<DoneInfo | null>(null)
  const [demo, setDemo] = useState(STATIC_DEMO)
  const abortRef = useRef<AbortController | null>(null)
  const mainRef = useRef<HTMLElement>(null)
  const bottomRef = useRef<HTMLDivElement>(null)
  const t = STRINGS[lang]

  useEffect(() => {
    document.documentElement.lang = lang
    document.title = t.title
    saveLang(lang)
  }, [lang, t])

  // The public demo (server started with DEMO=true) shows a notice that answers only quote the manual.
  useEffect(() => {
    if (STATIC_DEMO) return
    fetch('/api/health')
      .then((res) => (res.ok ? res.json() : null))
      .then((health) => setDemo(Boolean(health?.demo)))
      .catch(() => {})
  }, [])

  useEffect(() => {
    if (messages.length > 0) bottomRef.current?.scrollIntoView({ block: 'end' })
    else mainRef.current?.scrollTo({ top: 0 }) // the empty page starts with the examples
  }, [messages, showExamples])

  async function send(text: string) {
    const question = text.trim()
    if (!question || status === 'streaming') return

    const history: ChatMessage[] = [...messages, { role: 'user', content: question }]
    setMessages([...history, { role: 'assistant', content: '' }])
    setInput('')
    setShowExamples(false)
    setError(null)
    setStatus('streaming')

    const controller = new AbortController()
    abortRef.current = controller

    // Append each streamed piece to the last (assistant) message.
    const appendToAnswer = (text: string) =>
      setMessages((prev) => {
        const next = prev.slice()
        const last = next[next.length - 1]
        next[next.length - 1] = { ...last, content: last.content + text }
        return next
      })

    const setSources = (sources: Source[]) =>
      setMessages((prev) => {
        const next = prev.slice()
        next[next.length - 1] = { ...next[next.length - 1], sources }
        return next
      })

    try {
      const ask = STATIC_DEMO ? (await import('./demo')).askDemo : askStream
      await ask(history, controller.signal, {
        onSources: setSources,
        onDelta: appendToAnswer,
        onDone: (info) => {
          setLastUsage(info)
          if (info.message) setError(info.message)
          if (info.stop_reason === 'max_tokens') setError(t.cutOff)
        },
        onError: setError,
      })
    } catch (e) {
      if ((e as Error).name !== 'AbortError')
        setError(demo ? t.offlineDemo : t.offline)
    } finally {
      abortRef.current = null
      setStatus('idle')
      // Drop an empty answer bubble (stopped or failed before any text arrived).
      setMessages((prev) => {
        const last = prev[prev.length - 1]
        return last?.role === 'assistant' && last.content === '' ? prev.slice(0, -1) : prev
      })
    }
  }

  function stop() {
    abortRef.current?.abort()
  }

  function newChat() {
    stop()
    setMessages([])
    setError(null)
    setLastUsage(null)
    setShowExamples(false)
  }

  const streaming = status === 'streaming'

  return (
    <div className="flex h-dvh flex-col bg-slate-50 text-slate-800">
      <header className="flex items-center justify-between gap-3 border-b border-slate-200 bg-white px-4 py-3">
        <div>
          <h1 className="text-base font-semibold">{t.title}</h1>
          <p className="text-xs text-slate-500">{t.subtitle}</p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <label htmlFor="lang" className="sr-only">
            {t.language}
          </label>
          <select
            id="lang"
            value={lang}
            onChange={(e) => setLang(e.target.value as Lang)}
            className="rounded border border-slate-300 bg-white px-2 py-1.5 text-sm hover:bg-slate-100"
          >
            {LANGS.map((l) => (
              <option key={l.code} value={l.code}>
                {l.label}
              </option>
            ))}
          </select>
          <button
            type="button"
            onClick={newChat}
            disabled={messages.length === 0}
            className="rounded border border-slate-300 px-3 py-1.5 text-sm whitespace-nowrap hover:bg-slate-100 disabled:opacity-40"
          >
            {t.newChat}
          </button>
        </div>
      </header>

      {demo && (
        <p className="border-b border-blue-200 bg-blue-50 px-4 py-2 text-xs text-blue-900">
          <strong className="font-semibold">{t.demoLabel}</strong> {t.demoNote}{' '}
          <a
            href="https://github.com/piyawat-saetan/ai-doc-assistant"
            className="underline hover:text-blue-700"
            target="_blank"
            rel="noreferrer"
          >
            {t.sourceLink}
          </a>
        </p>
      )}

      <main ref={mainRef} className="flex-1 overflow-y-auto">
        <div className="mx-auto max-w-2xl space-y-4 px-4 py-6">
          {messages.length === 0 && (
            <div className="space-y-1">
              <h2 className="text-lg font-semibold">{t.introTitle}</h2>
              <p className="text-sm text-slate-600">{t.intro}</p>
            </div>
          )}

          {messages.map((m, i) => (
            <div key={i} className={m.role === 'user' ? 'flex justify-end' : 'flex justify-start'}>
              <div
                className={
                  m.role === 'user'
                    ? 'max-w-[85%] rounded-lg bg-blue-700 px-3 py-2 text-sm whitespace-pre-wrap text-white'
                    : 'max-w-[85%] rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm'
                }
              >
                {m.role === 'user' ? (
                  m.content
                ) : m.content ? (
                  <Answer content={m.content} sources={m.sources} t={t} />
                ) : streaming && i === messages.length - 1 ? (
                  <span className="text-slate-400">{t.thinking}</span>
                ) : null}
              </div>
            </div>
          ))}

          {error && (
            <p role="alert" className="rounded border border-red-300 bg-red-50 px-3 py-2 text-sm text-red-800">
              {error}
            </p>
          )}
          {(messages.length === 0 || showExamples) && <Suggestions lang={lang} disabled={streaming} onPick={send} />}
          <div ref={bottomRef} />
        </div>
      </main>

      <footer className="border-t border-slate-200 bg-white">
        {messages.length > 0 && (
          <div className="mx-auto max-w-2xl px-4 pt-2">
            <button
              type="button"
              aria-expanded={showExamples}
              onClick={() => setShowExamples((v) => !v)}
              className="text-xs text-blue-800 underline hover:text-blue-600"
            >
              {showExamples ? t.hideExamples : t.showExamples}
            </button>
          </div>
        )}
        <form
          className="mx-auto flex max-w-2xl gap-2 px-4 py-3"
          onSubmit={(e) => {
            e.preventDefault()
            send(input)
          }}
        >
          <label htmlFor="question" className="sr-only">
            {t.question}
          </label>
          <textarea
            id="question"
            rows={2}
            value={input}
            maxLength={4000}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                send(input)
              }
            }}
            placeholder={t.placeholder}
            className="flex-1 resize-none rounded border border-slate-300 px-3 py-2 text-sm focus:border-blue-600 focus:outline-none"
          />
          {streaming ? (
            <button type="button" onClick={stop} className="rounded bg-slate-700 px-4 text-sm font-medium text-white hover:bg-slate-800">
              {t.stop}
            </button>
          ) : (
            <button
              type="submit"
              disabled={!input.trim()}
              className="rounded bg-blue-700 px-4 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-40"
            >
              {t.send}
            </button>
          )}
        </form>
        {lastUsage && !demo && (
          <p className="mx-auto max-w-2xl px-4 pb-2 text-xs text-slate-400">
            {t.usage(lastUsage.input_tokens, lastUsage.output_tokens)}
          </p>
        )}
      </footer>
    </div>
  )
}
