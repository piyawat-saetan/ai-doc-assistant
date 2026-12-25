import { Fragment, type ReactNode } from 'react'

type Cite = (n: number) => ReactNode

// [1] | **bold** | *italic* | `code`
const INLINE = /\[(\d+)\]|\*\*(.+?)\*\*|\*([^*\n]+)\*|`([^`\n]+)`/g

function inline(text: string, cite?: Cite): ReactNode[] {
  const out: ReactNode[] = []
  let last = 0
  for (const m of text.matchAll(INLINE)) {
    out.push(text.slice(last, m.index))
    last = m.index + m[0].length
    const key = m.index
    if (m[1]) out.push(<Fragment key={key}>{cite ? cite(Number(m[1])) : m[0]}</Fragment>)
    else if (m[2]) out.push(<strong key={key}>{inline(m[2], cite)}</strong>)
    else if (m[3]) out.push(<em key={key}>{inline(m[3], cite)}</em>)
    else out.push(<code key={key} className="rounded bg-slate-100 px-1">{m[4]}</code>)
  }
  out.push(text.slice(last))
  return out
}

const cells = (row: string) => row.trim().replace(/^\||\|$/g, '').split('|').map((c) => c.trim())

function Table({ rows, cite }: { rows: string[]; cite?: Cite }) {
  const [head, ...body] = rows.filter((r) => !/^[\s|:-]+$/.test(r) || !r.includes('-')).map(cells)
  if (!head) return null
  return (
    <div className="my-2 overflow-x-auto">
      <table className="w-full border-collapse text-xs">
        <thead>
          <tr>
            {head.map((c, i) => (
              <th key={i} scope="col" className="border border-slate-200 bg-slate-50 px-2 py-1 text-left font-semibold">
                {inline(c, cite)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {body.map((r, i) => (
            <tr key={i}>
              {r.map((c, j) => (
                <td key={j} className="border border-slate-200 px-2 py-1 align-top">
                  {inline(c, cite)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

// The small part of Markdown that the manual and the answers use: bold, italic, code and tables.
// Lists and line breaks are kept as typed.
export function RichText({ text, cite }: { text: string; cite?: Cite }) {
  const blocks: { table: boolean; lines: string[] }[] = []
  for (const line of text.split('\n')) {
    const table = line.startsWith('|')
    const cur = blocks[blocks.length - 1]
    if (cur && cur.table === table) cur.lines.push(line)
    else blocks.push({ table, lines: [line] })
  }
  return (
    <>
      {blocks.map((b, i) =>
        b.table ? (
          <Table key={i} rows={b.lines} cite={cite} />
        ) : (
          <div key={i} className="whitespace-pre-wrap">
            {inline(b.lines.join('\n'), cite)}
          </div>
        ),
      )}
    </>
  )
}
