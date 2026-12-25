# ai-doc-assistant

Ask questions about a system manual, in English or Thai, and get answers with citations to the exact section.

**[Try the live demo](https://piyawat-saetan.github.io/ai-doc-assistant/)** (free, no sign-up, no AI model called)

| Example questions (English) | Answer from the manual (Thai) |
|---|---|
| ![Start page with example questions by topic](screenshots/home-en.png) | ![A Thai answer with numbered sources](screenshots/answer-th.png) |

The screenshots show demo mode: answers quote the manual word for word, no AI model is called.

- **Web:** React + TypeScript + Vite + Tailwind
- **Server:** Go (Gin)
- **Model:** Claude API
- **Data:** a fictional clinic appointment system manual (21 topics, English in `docs/` and Thai in `docs/th/`)

> Work in progress. Status: streaming chat with `[n]` citations; keyword search (BM25) or embedding search (Voyage AI). Not yet tried against the real APIs.

## Run locally

```sh
cd server
cp .env.example .env   # then put your ANTHROPIC_API_KEY in .env
go run .               # http://localhost:8080/api/health
```

No API key yet? Set `MOCK_LLM=true` in `server/.env`. The chat then streams a canned answer
instead of calling Claude, so you can try the UI for free. Put `mock-error` in a question to see the error state.

```sh
cd web
npm install
npm run dev         # http://localhost:5173
```

## Live demo on GitHub Pages

GitHub Pages cannot run the Go server, so `npm run build:pages` makes a static build where the browser does the keyword search
(`web/src/demo/`, a TypeScript copy of the server's demo mode). `npm test` checks that both give the same sections, scores and
answers on over 100 questions. `.github/workflows/pages.yml` tests and publishes it on every push to `main`.

## Demo with the server (free to run)

`DEMO=true` is for a public deployment: answers quote the best-matching section and search is keyword-only, so neither
Claude nor Voyage is called, whatever keys are set. The page says so in a banner. The manual search and the `[n]` citations are real.

```sh
docker build -t ai-doc-assistant .
docker run -p 8080:8080 ai-doc-assistant   # web app + API on http://localhost:8080
```

`render.yaml` deploys the same image to Render's free plan from `main` (it sleeps when idle; the first visit after that takes about a minute).
Without Docker: build the web app (`npm run build` in `web/`), then run the server with `DEMO=true WEB_DIR=../web/dist`.

## Languages

- The **language menu** changes the interface text (`web/src/i18n.ts`, a typed dictionary, no i18n library). The choice is remembered.
- The **answer** follows the question: Thai letters search the Thai manual, anything else the English one.
- Thai has no spaces between words, so keyword search indexes Thai as overlapping 3-letter pieces (`server/search.go`).
- The start page lists **example questions for every topic** (`web/src/suggestions.json`). A server test checks that each one
  finds the right section, and the same section in both languages.

## Evals

30 questions with expected answers, fixed before the first run ([evals/README.md](evals/README.md)).
`cd server && go run . eval` scores retrieval for free; `go run . eval -answers` also asks Claude.

Retrieval results, 2026-12-03 (right section in the top 4 sections sent to the model; MRR = how high it ranks):

| Questions | Keyword (BM25) | Embeddings (Voyage `voyage-4`) |
|---|---|---|
| English (18) | 17/18 (94%), MRR 0.86 | 18/18 (100%), MRR 1.00 |
| Thai (7) | 1/7 (14%), MRR 0.04 | 7/7 (100%), MRR 1.00 |

These runs search the English manual only, before the Thai one was added.
Keyword search cannot match Thai questions to an English manual, and misses synonyms ("move" vs "reschedule").
Embeddings fix both on this set, but rank every question first, so v1 is too easy to measure further changes.

**v2** (32 harder questions: paraphrases, informal Thai, look-alike topics, questions needing two sections):

| Questions | Keyword (BM25) | Embeddings (Voyage `voyage-4`) |
|---|---|---|
| English (16) | 9/16 (56%), MRR 0.40 | 16/16 (100%), MRR 0.83 |
| Thai (8) | 0/8 (0%), MRR 0.00 | 8/8 (100%), MRR 0.94 |
| Needs two sections (3) | 1/3, MRR 0.11 | 3/3, MRR 0.44 |

Embeddings still find every needed section in the top 4; the room left is in ranking (MRR), most of all for questions
that need two sections. Answer quality (citations, "not in the manual", attacks) is not measured yet.

## Roadmap

1. Streaming chat with Claude
2. Answers grounded in the manual, with citations
3. Eval set (English + Thai questions) with a scoring script
4. Embedding search, measured against the same evals
5. Prompt-injection and patient-data safety checks
