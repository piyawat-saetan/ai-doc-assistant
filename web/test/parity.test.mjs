// The browser demo search must give the same results as the Go server.
// golden.json is written by the Go test: cd server && UPDATE_GOLDEN=1 go test -run TestDemoGolden .
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { createSearch, demoAnswer, hasThai } from '../src/demo/search.ts'

const docs = (dir) => {
  const url = new URL(dir, import.meta.url)
  return readdirSync(url)
    .filter((f) => f.endsWith('.md'))
    .map((f) => ({ id: f.slice(0, -3), text: readFileSync(new URL(f, url), 'utf8') }))
}
const search = createSearch(docs('../../docs/'), docs('../../docs/th/'))
const golden = JSON.parse(readFileSync(new URL('./golden.json', import.meta.url), 'utf8'))

test(`browser search matches the server on ${golden.length} questions`, () => {
  assert.ok(golden.length > 100)
  for (const g of golden) {
    const hits = search(g.question)
    assert.deepEqual(hits.map((h) => h.id), g.hits ?? [], g.question)
    hits.forEach((h, i) => assert.ok(Math.abs(h.score - g.scores[i]) < 1e-9, `${g.question}: score ${i}`))
    assert.equal(demoAnswer(hasThai(g.question), hits), g.answer, g.question)
  }
})
