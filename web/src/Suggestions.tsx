import { STRINGS, type Lang } from './i18n'
import groups from './suggestions.json'

type Props = { lang: Lang; disabled: boolean; onPick: (question: string) => void }

// Example questions by topic. They cover all 21 manual topics, and a server test
// (TestSuggestedQuestions) checks that each one finds the right section in both languages.
export function Suggestions({ lang, disabled, onPick }: Props) {
  const names: Record<string, string> = STRINGS[lang].groups
  return (
    <div className="grid gap-x-6 gap-y-5 sm:grid-cols-2">
      {groups.map((g) => (
        <section key={g.id}>
          <h3 className="mb-1.5 text-sm font-semibold text-slate-700">{names[g.id]}</h3>
          <ul className="space-y-1.5">
            {g.items.map((item) => (
              <li key={item.doc}>
                <button
                  type="button"
                  disabled={disabled}
                  onClick={() => onPick(item[lang])}
                  className="w-full rounded border border-slate-200 bg-white px-3 py-2 text-left text-sm hover:border-blue-400 hover:bg-blue-50 disabled:opacity-40"
                >
                  {item[lang]}
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}
