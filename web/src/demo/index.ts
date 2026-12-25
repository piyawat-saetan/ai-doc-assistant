import type { AskHandlers, ChatMessage } from '../askStream'
import { createSearch, demoAnswer, hasThai, toSources, type RawDoc } from './search'

// The manual is bundled into the static build. Only this file imports it, and only that build loads this file.
const raw = (files: Record<string, string>): RawDoc[] =>
  Object.entries(files).map(([path, text]) => ({ id: path.replace(/^.*\/|\.md$/g, ''), text }))

const search = createSearch(
  raw(import.meta.glob<string>('../../../docs/*.md', { query: '?raw', import: 'default', eager: true })),
  raw(import.meta.glob<string>('../../../docs/th/*.md', { query: '?raw', import: 'default', eager: true })),
)

const DELAY_MS = 20

// Same events as POST /api/ask on a DEMO=true server, without a server.
export async function askDemo(messages: ChatMessage[], signal: AbortSignal, h: AskHandlers) {
  const question = messages[messages.length - 1].content.trim()
  const hits = search(question)
  h.onSources(toSources(hits))
  for (const piece of demoAnswer(hasThai(question), hits).match(/\s+|\S{1,6}\s*/gu) ?? []) {
    await new Promise((resolve) => setTimeout(resolve, DELAY_MS))
    if (signal.aborted) return
    h.onDelta(piece)
  }
  h.onDone({ stop_reason: 'end_turn', input_tokens: 0, output_tokens: 0 })
}
