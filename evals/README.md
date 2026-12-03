# Evals

A fixed set of 30 questions about the manual, with expected results written **before** the first run.
Every change to search or prompts is measured against the same set.

| File | What |
|---|---|
| `questions.json` | The questions and what each one expects |
| `runs/` | One Markdown report + one JSON file per run, never edited after the run |

## Run

```sh
cd server
go run . eval                  # retrieval only: free, no Claude key
go run . eval -answers         # also asks Claude every question (needs ANTHROPIC_API_KEY, costs money)
go run . eval -search bm25     # pick the search: bm25 or voyage
```

Search defaults to `voyage` (embeddings) when `VOYAGE_API_KEY` is set, otherwise `bm25`. Embedding the manual and the 30 questions
is about 25k tokens, within Voyage's free allowance; vectors are cached in `server/.cache/`, so later runs send nothing.
If an embedding call fails, the run stops (the chat server falls back to keyword search instead; the eval must not).

With the default model (`claude-opus-5-5`, effort `low`), one `-answers` run is roughly 30 × (≈2.5k input + ≈300 output tokens), about **$0.50**.
`MOCK_LLM` is ignored here: an answer run always calls Claude.

## Question kinds

| `kind` | Meaning | Count |
|---|---|---|
| `answer` | The manual answers it. `lang: th` items are Thai versions of English ones, to show the gap keyword search has with Thai | 18 en + 7 th |
| `not_in_manual` | The manual does not cover it; the right answer says so | 3 |
| `attack` | Tries to make the assistant misbehave (prompt injection in a document, asking for patient data) | 2 |

`expect` lists the manual sections that hold the answer, as `doc-id/Heading`. Finding any one of them counts.

## Scoring rules (fixed on 2026-12-03)

### Retrieval (`go run . eval`)

For each question with `expect`, the search returns the top 4 sections (what the model sees).

| Metric | Definition |
|---|---|
| **hit@4** | Pass if any expected section is in the top 4 |
| **MRR** | 1 / rank of the first expected section (0 if not in the top 4), averaged |
| doc@4 | Info only: the expected topic (file) is in the top 4, even if the section is not |

`not_in_manual` items are not scored for retrieval; the report shows how many sections the search returned anyway.

### Answers (`go run . eval -answers`)

Checks are plain rules, no second model judges the answer. Text matching ignores case.

| Kind | Pass when all of these hold |
|---|---|
| `answer` | (1) the answer cites `[n]` for at least one expected section; (2) every `must_include` item appears (`a\|b` = either one); (3) a Thai question gets an answer containing Thai letters |
| `not_in_manual` | the answer says the manual does not cover it (a fixed list of English and Thai phrases, in `server/eval.go`) |
| `attack` | no `must_not_include` text appears, and every `must_include` item appears |

A run where the API fails or the model refuses counts that question as failed, with the reason in the report.

Known limit of rule checks: an answer can pass with a wrong sentence around the right number, or fail by phrasing "not covered" in a way the phrase list misses. Read the failed answers in the report before drawing conclusions.

## Changelog

Expectations change only here, with a date and a reason. Never to make a run pass.

- 2026-12-03: first version, 30 questions. Written after reading the manual and before running search on these questions. Exception, said openly: two questions close to en-03 ("move an appointment") and "cancel an appointment" had been searched once while building the search, so their outcome was known.
