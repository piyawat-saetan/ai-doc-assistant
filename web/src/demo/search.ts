// Browser copy of the server's demo mode, for GitHub Pages, which cannot run the Go server.
// It must behave like server/docs.go, search.go, lang.go and mock.go (demoAnswer).
// web/test/parity.test.mjs compares both on the same questions; change them together.

import type { Source } from '../askStream'

export type RawDoc = { id: string; text: string }

type Chunk = { id: string; doc_id: string; title: string; heading: string; text: string }
export type Hit = Chunk & { score: number }

const TOP_K = 4
const BM25_K1 = 1.2
const BM25_B = 0.75
const THAI_MIN_MATCH = 0.25

const THAI = /\p{Script=Thai}/u
export const hasThai = (s: string) => THAI.test(s)

function parseDoc({ id, text }: RawDoc): Chunk[] {
  let title = ''
  const sections: { heading: string; body: string[] }[] = []
  for (const line of text.replaceAll('\r\n', '\n').split('\n')) {
    if (line.startsWith('## ')) sections.push({ heading: line.slice(3).trim(), body: [] })
    else if (line.startsWith('# ') && !title) title = line.slice(2).trim()
    else {
      if (sections.length === 0) sections.push({ heading: 'Overview', body: [] })
      sections[sections.length - 1].body.push(line)
    }
  }
  return sections
    .map((s) => ({ heading: s.heading, text: s.body.join('\n').trim() }))
    .filter((s) => s.text !== '')
    .map((s, i) => ({ id: `${id}#${i}`, doc_id: id, title, ...s }))
}

const STOPWORDS = new Set(
  `a an and are as at be by can do does for from has have how i
  if in is it its me my of on or so that the then there this to up was we what when where
  which who why will with you your should would could`.split(/\s+/),
)

// Longer phrases come before the shorter ones they contain; the first match wins, as in Go.
const THAI_WORDS: [string, string][] = [
  ['คนไข้', 'ผู้ป่วย'],
  ['หมอ', 'แพทย์'],
  ['ใบนัด', 'บัตรนัด'],
  ...[
    'ต้องทำยังไง', 'ทำยังไง', 'ยังไง', 'อย่างไร', 'อะไรบ้าง', 'คืออะไร', 'อะไร', 'ได้บ้าง', 'ได้ไหม', 'ไหม',
    'เท่าไร', 'เท่าไหร่', 'แค่ไหน', 'ที่ไหน', 'ตรงไหน', 'เมื่อไร', 'ใคร', 'เป็น', 'วันนี้', 'ครับ', 'ค่ะ', 'คะ',
  ].map((w): [string, string] => [w, ' ']),
]
const THAI_MAP = new Map(THAI_WORDS)
const THAI_WORDS_RE = new RegExp(THAI_WORDS.map(([w]) => w).join('|'), 'g')

function thaiPieces(s: string): string[] {
  const r = Array.from(s)
  if (r.length <= 3) return [s]
  return r.slice(0, -2).map((_, i) => r.slice(i, i + 3).join(''))
}

function stem(w: string): string {
  const bytes = new TextEncoder().encode(w).length // Go's len() counts bytes
  return bytes > 3 && w.endsWith('s') && !w.endsWith('ss') ? w.slice(0, -1) : w
}

export function tokenize(s: string): string[] {
  return s
    .toLowerCase()
    .replace(THAI_WORDS_RE, (w) => THAI_MAP.get(w)!)
    .split(/[^\p{L}\p{Nd}\p{Script=Thai}]+/u)
    .filter(Boolean)
    .flatMap((w) => (hasThai(w) ? thaiPieces(w) : STOPWORDS.has(w) ? [] : [stem(w)]))
}

class SearchIndex {
  private chunks: Chunk[]
  private tf: Map<string, number>[] = []
  private length: number[] = []
  private df = new Map<string, number>()
  private avgLen: number
  private minMatch: number

  constructor(chunks: Chunk[], minMatch: number) {
    this.chunks = chunks
    this.minMatch = minMatch
    for (const c of chunks) {
      const terms = tokenize(`${c.title} ${c.heading} ${c.heading} ${c.text}`)
      const tf = new Map<string, number>()
      for (const t of terms) tf.set(t, (tf.get(t) ?? 0) + 1)
      for (const t of tf.keys()) this.df.set(t, (this.df.get(t) ?? 0) + 1)
      this.tf.push(tf)
      this.length.push(terms.length)
    }
    this.avgLen = this.length.reduce((a, b) => a + b, 0) / Math.max(chunks.length, 1)
  }

  search(query: string, k: number): Hit[] {
    const terms = [...new Set(tokenize(query))]
    const n = this.chunks.length
    const hits: Hit[] = []
    this.tf.forEach((tf, i) => {
      let score = 0
      let matched = 0
      let total = 0
      for (const t of terms) {
        const df = this.df.get(t) ?? 0
        const idf = Math.log(1 + (n - df + 0.5) / (df + 0.5))
        total += idf
        const f = tf.get(t) ?? 0
        if (f === 0) continue
        matched += idf
        const norm = 1 - BM25_B + (BM25_B * this.length[i]) / this.avgLen
        score += (idf * f * (BM25_K1 + 1)) / (f + BM25_K1 * norm)
      }
      if (score > 0 && matched >= this.minMatch * total) hits.push({ ...this.chunks[i], score })
    })
    return hits.sort((a, b) => b.score - a.score).slice(0, k)
  }
}

const stripComments = (s: string) => s.replace(/\s*<!--[\s\S]*?-->/g, '')

export function toSources(hits: Hit[]): Source[] {
  return hits.map(({ score: _score, ...c }, i) => ({ n: i + 1, ...c, text: stripComments(c.text) }))
}

export function demoAnswer(thai: boolean, hits: Hit[]): string {
  if (hits.length === 0) {
    return thai
      ? 'คู่มือไม่ได้พูดถึงเรื่องนี้ ลองเลือกจากคำถามตัวอย่างดูได้'
      : 'The manual does not cover this. Try one of the example questions.'
  }
  const [best, next] = hits
  const intro = thai ? 'ส่วนที่ตรงที่สุดในคู่มือคือ' : 'The closest section in the manual is'
  const also = thai ? 'ดูเพิ่มเติม' : 'See also'
  let out = `${intro} **${best.title} › ${best.heading}** [1]\n\n${stripComments(best.text)}`
  if (next) out += `\n\n${also}: ${next.title} › ${next.heading} [2]`
  return out
}

// Thai questions search the Thai manual, anything else the English one.
export function createSearch(en: RawDoc[], th: RawDoc[]): (question: string) => Hit[] {
  const load = (docs: RawDoc[]) => [...docs].sort((a, b) => (a.id < b.id ? -1 : 1)).flatMap(parseDoc)
  const enIndex = new SearchIndex(load(en), 0)
  const thIndex = new SearchIndex(
    load(th).map((c) => (c.heading === 'Overview' ? { ...c, heading: 'ภาพรวม' } : c)),
    THAI_MIN_MATCH,
  )
  return (q) => (hasThai(q) ? thIndex : enIndex).search(q, TOP_K)
}
