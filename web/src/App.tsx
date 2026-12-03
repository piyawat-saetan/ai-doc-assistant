import { useEffect, useRef, useState } from 'react'
import { Answer } from './Answer'
import { askStream, type ChatMessage, type DoneInfo, type Source } from './askStream'

type Status = 'idle' | 'streaming'

export default function App() {
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [input, setInput] = useState('')
  const [status, setStatus] = useState<Status>('idle')
  const [error, setError] = useState<string | null>(null)
  const [lastUsage, setLastUsage] = useState<DoneInfo | null>(null)
  const [demo, setDemo] = useState(false)
  const abortRef = useRef<AbortController | null>(null)
  const bottomRef = useRef<HTMLDivElement>(null)

  // The public demo (server started with DEMO=true) shows a notice that answers are canned.
  useEffect(() => {
    fetch('/api/health')
      .then((res) => (res.ok ? res.json() : null))
      .then((health) => setDemo(Boolean(health?.demo)))
      .catch(() => {})
  }, [])

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: 'end' })
  }, [messages])

  async function send() {
    const question = input.trim()
    if (!question || status === 'streaming') return

    const history: ChatMessage[] = [...messages, { role: 'user', content: question }]
    setMessages([...history, { role: 'assistant', content: '' }])
    setInput('')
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
      await askStream(history, controller.signal, {
        onSources: setSources,
        onDelta: appendToAnswer,
        onDone: (info) => {
          setLastUsage(info)
          if (info.message) setError(info.message)
          if (info.stop_reason === 'max_tokens') setError('The answer was cut off because it hit the length limit.')
        },
        onError: setError,
      })
    } catch (e) {
      if ((e as Error).name !== 'AbortError')
        setError(
          demo
            ? 'Cannot reach the server. The free demo sleeps when idle and can take a minute to wake up; try again shortly.'
            : 'Cannot reach the server. Is "go run ." running in server/?',
        )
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
  }

  const streaming = status === 'streaming'

  return (
    <div className="flex h-dvh flex-col bg-slate-50 text-slate-800">
      <header className="flex items-center justify-between border-b border-slate-200 bg-white px-4 py-3">
        <div>
          <h1 className="text-base font-semibold">Manual Assistant</h1>
          <p className="text-xs text-slate-500">Clinic Appointment System (fictional) · answers cite the manual</p>
        </div>
        <button
          type="button"
          onClick={newChat}
          disabled={messages.length === 0}
          className="rounded border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-40"
        >
          New chat
        </button>
      </header>

      {demo && (
        <p className="border-b border-blue-200 bg-blue-50 px-4 py-2 text-xs text-blue-900">
          <strong className="font-semibold">Demo:</strong> answers are canned, so this page costs nothing to run. The manual
          search and the [n] citations are real (keyword search, so Thai questions find nothing here).{' '}
          <a
            href="https://github.com/piyawat-saetan/ai-doc-assistant"
            className="underline hover:text-blue-700"
            target="_blank"
            rel="noreferrer"
          >
            Source and eval results
          </a>
        </p>
      )}

      <main className="flex-1 overflow-y-auto">
        <div className="mx-auto max-w-2xl space-y-4 px-4 py-6">
          {messages.length === 0 && (
            <p className="text-sm text-slate-500">Ask a question about the appointment system, in English or Thai.</p>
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
                  <Answer content={m.content} sources={m.sources} />
                ) : streaming && i === messages.length - 1 ? (
                  <span className="text-slate-400">Thinking…</span>
                ) : null}
              </div>
            </div>
          ))}

          {error && (
            <p role="alert" className="rounded border border-red-300 bg-red-50 px-3 py-2 text-sm text-red-800">
              {error}
            </p>
          )}
          <div ref={bottomRef} />
        </div>
      </main>

      <footer className="border-t border-slate-200 bg-white">
        <form
          className="mx-auto flex max-w-2xl gap-2 px-4 py-3"
          onSubmit={(e) => {
            e.preventDefault()
            send()
          }}
        >
          <label htmlFor="question" className="sr-only">
            Question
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
                send()
              }
            }}
            placeholder="How do I cancel an appointment?"
            className="flex-1 resize-none rounded border border-slate-300 px-3 py-2 text-sm focus:border-blue-600 focus:outline-none"
          />
          {streaming ? (
            <button type="button" onClick={stop} className="rounded bg-slate-700 px-4 text-sm font-medium text-white hover:bg-slate-800">
              Stop
            </button>
          ) : (
            <button
              type="submit"
              disabled={!input.trim()}
              className="rounded bg-blue-700 px-4 text-sm font-medium text-white hover:bg-blue-800 disabled:opacity-40"
            >
              Send
            </button>
          )}
        </form>
        {lastUsage && !demo && (
          <p className="mx-auto max-w-2xl px-4 pb-2 text-xs text-slate-400">
            Last answer: {lastUsage.input_tokens} input · {lastUsage.output_tokens} output tokens
          </p>
        )}
      </footer>
    </div>
  )
}
