// A manual section the answer may cite as [n].
export type Source = {
  n: number
  id: string
  doc_id: string
  title: string
  heading: string
  text: string
}

// sources is shown in the UI only; it is not sent back to the server.
export type ChatMessage = { role: 'user' | 'assistant'; content: string; sources?: Source[] }

export type DoneInfo = {
  stop_reason: string
  input_tokens: number
  output_tokens: number
  message?: string
}

export type AskHandlers = {
  onSources: (sources: Source[]) => void
  onDelta: (text: string) => void
  onDone: (info: DoneInfo) => void
  onError: (message: string) => void
}

// POST the conversation to /api/ask and read the Server-Sent Events it streams back.
// EventSource only supports GET, so the stream is parsed by hand from fetch().
export async function askStream(messages: ChatMessage[], signal: AbortSignal, h: AskHandlers) {
  const res = await fetch('/api/ask', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ messages: messages.map(({ role, content }) => ({ role, content })) }),
    signal,
  })

  if (!res.ok || !res.body) {
    const body = await res.json().catch(() => null)
    h.onError(body?.message ?? `Server returned ${res.status}.`)
    return
  }

  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  let buffer = ''
  for (;;) {
    const { value, done } = await reader.read()
    if (done) break
    buffer += value

    // Events are separated by a blank line.
    let end
    while ((end = buffer.indexOf('\n\n')) !== -1) {
      const raw = buffer.slice(0, end)
      buffer = buffer.slice(end + 2)

      let event = 'message'
      let data = ''
      for (const line of raw.split('\n')) {
        if (line.startsWith('event: ')) event = line.slice(7)
        else if (line.startsWith('data: ')) data += line.slice(6)
      }
      if (!data) continue
      const payload = JSON.parse(data)

      if (event === 'sources') h.onSources(payload.sources ?? [])
      else if (event === 'delta') h.onDelta(payload.text)
      else if (event === 'done') h.onDone(payload)
      else if (event === 'error') h.onError(payload.message)
    }
  }
}
