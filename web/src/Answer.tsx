import { useState } from 'react'
import type { Source } from './askStream'
import type { Strings } from './i18n'
import { RichText } from './RichText'

const CITE = /\[(\d+)\]/g

// Numbers cited as [n] in the text that match a source, in order of first use.
function citedNumbers(text: string, sources: Source[]): number[] {
  const known = new Set(sources.map((s) => s.n))
  const out: number[] = []
  for (const m of text.matchAll(CITE)) {
    const n = Number(m[1])
    if (known.has(n) && !out.includes(n)) out.push(n)
  }
  return out
}

// An assistant answer: [n] citations become buttons, and the cited manual sections are listed
// under the text. Clicking either opens the section's original text.
export function Answer({ content, sources = [], t }: { content: string; sources?: Source[]; t: Strings }) {
  const [open, setOpen] = useState<number | null>(null)
  const byN = new Map(sources.map((s) => [s.n, s]))
  const cited = citedNumbers(content, sources)
  const toggle = (n: number) => setOpen((cur) => (cur === n ? null : n))

  const cite = (n: number) => {
    const src = byN.get(n)
    if (!src) return `[${n}]`
    return (
      <button
        type="button"
        onClick={() => toggle(n)}
        title={`${src.title} › ${src.heading}`}
        aria-label={t.source(n, src.title, src.heading)}
        className={`mx-0.5 rounded px-1 align-baseline text-xs font-medium ${
          open === n ? 'bg-blue-700 text-white' : 'bg-blue-50 text-blue-800 hover:bg-blue-100'
        }`}
      >
        {n}
      </button>
    )
  }

  return (
    <>
      <RichText text={content} cite={cite} />

      {cited.length > 0 && (
        <div className="mt-3 border-t border-slate-200 pt-2">
          <p className="mb-1 text-xs font-medium text-slate-500">{t.sources}</p>
          <ul className="space-y-1">
            {cited.map((n) => {
              const s = byN.get(n)!
              const isOpen = open === n
              return (
                <li key={n}>
                  <button
                    type="button"
                    onClick={() => toggle(n)}
                    aria-expanded={isOpen}
                    className="flex w-full items-start gap-2 rounded px-1 py-0.5 text-left text-xs hover:bg-slate-50"
                  >
                    <span className="mt-px rounded bg-blue-50 px-1 font-medium text-blue-800">{n}</span>
                    <span className="flex-1">
                      {s.title} <span className="text-slate-400">›</span> {s.heading}
                    </span>
                    <span className="text-slate-400">{isOpen ? t.hide : t.show}</span>
                  </button>
                  {isOpen && (
                    <blockquote className="mt-1 ml-6 rounded border-l-2 border-blue-300 bg-slate-50 px-3 py-2 text-xs text-slate-700">
                      <RichText text={s.text} />
                    </blockquote>
                  )}
                </li>
              )
            })}
          </ul>
        </div>
      )}
    </>
  )
}
