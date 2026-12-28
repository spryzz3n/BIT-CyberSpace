import { X } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { Button } from '../../components/ui/Button'
import { BusyLabel } from '../../components/ui/Feedback'
import { SearchInput } from '../../components/ui/SearchInput'
import { errorMessage } from '../../services/api'
import { adminApi } from '../../services/assessments'
import type { QuestionRule, QuestionRules, QuestionRulesInput, RuleAudience, RuleStudent } from '../../types/levels'

const audiences: Array<{ value: RuleAudience; label: string }> = [
  { value: 'off', label: 'Off' },
  { value: 'all', label: 'All students' },
  { value: 'students', label: 'Specific students' },
]
const shownResults = 8

// QuestionRulesForm sets who always gets a question and who never does.
export function QuestionRulesForm({ initial, onSubmit, onCancel }: {
  initial: QuestionRules
  onSubmit: (input: QuestionRulesInput) => Promise<void>
  onCancel: () => void
}) {
  const [always, setAlways] = useState(initial.default)
  const [omit, setOmit] = useState(initial.omit)
  const [busy, setBusy] = useState(false)

  const bothAll = always.for === 'all' && omit.for === 'all'
  const nobodyChosen = [always, omit].some((rule) => rule.for === 'students' && rule.students.length === 0)
  const inBoth = always.for === 'students' && omit.for === 'students'
    ? always.students.filter((s) => omit.students.some((o) => o.id === s.id)) : []
  const problem = bothAll ? 'A question cannot be both default and omitted for all students.'
    : inBoth.length ? `${inBoth.map((s) => s.name).join(', ')}: choose either default or omit.`
      : ''

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    const input = (rule: QuestionRule) => ({ for: rule.for, studentIds: rule.for === 'students' ? rule.students.map((s) => s.id) : [] })
    try {
      await onSubmit({ default: input(always), omit: input(omit) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-5">
      <RuleField title="Default question" name="default" rule={always} onChange={setAlways}
        hint="These students always get this question. The rest of their questions stay random." />
      <RuleField title="Omit question" name="omit" rule={omit} onChange={setOmit}
        hint="These students never get this question." />
      <p className="text-xs text-secondary">
        A choice for a specific student beats the one for all students. For example, omit a question for everyone but keep it as default for one student.
      </p>
      {problem && <p role="alert" className="text-sm text-danger">{problem}</p>}
      <div className="flex justify-end gap-2 border-t border-border pt-4">
        <Button variant="secondary" type="button" disabled={busy} onClick={onCancel}>Cancel</Button>
        <Button type="submit" disabled={busy || nobodyChosen || Boolean(problem)}>{busy ? <BusyLabel>Saving</BusyLabel> : 'Save options'}</Button>
      </div>
    </form>
  )
}

function RuleField({ title, hint, name, rule, onChange }: {
  title: string
  hint: string
  name: string
  rule: QuestionRule
  onChange: (rule: QuestionRule) => void
}) {
  return (
    <fieldset className="rounded-lg border border-border p-4">
      <legend className="px-1 text-sm font-semibold text-strong">{title}</legend>
      <p className="text-xs text-secondary">{hint}</p>
      <div className="mt-3 flex flex-wrap gap-x-6 gap-y-2 text-sm text-strong">
        {audiences.map(({ value, label }) => (
          <label key={value} className="flex items-center gap-2">
            <input type="radio" name={name} checked={rule.for === value} onChange={() => onChange({ ...rule, for: value })} />
            {label}
          </label>
        ))}
      </div>
      {rule.for === 'students' && (
        <StudentPicker chosen={rule.students} onChange={(students) => onChange({ ...rule, students })} />
      )}
    </fieldset>
  )
}

function StudentPicker({ chosen, onChange }: { chosen: RuleStudent[]; onChange: (students: RuleStudent[]) => void }) {
  const [search, setSearch] = useState('')
  const [found, setFound] = useState<RuleStudent[] | null>(null)
  const [error, setError] = useState('')

  // The server filters; a short pause avoids a request per keystroke.
  useEffect(() => {
    const query = search.trim()
    if (!query) { setFound(null); setError(''); return }
    let current = true
    const timer = window.setTimeout(() => {
      adminApi.students(query)
        .then((students) => { if (current) { setFound(students); setError('') } })
        .catch((err) => { if (current) setError(errorMessage(err, 'Students could not be searched.')) })
    }, 250)
    return () => { current = false; window.clearTimeout(timer) }
  }, [search])

  const matches = (found ?? []).filter((s) => !chosen.some((c) => c.id === s.id))
  return (
    <div className="mt-4 space-y-3">
      {chosen.length === 0 ? (
        <p className="text-sm text-secondary">Choose at least one student.</p>
      ) : (
        <ul className="flex flex-wrap gap-2" aria-label="Chosen students">
          {chosen.map((s) => (
            <li key={s.id} className="inline-flex items-center gap-1 rounded-lg border border-border bg-app py-1 pl-2.5 pr-1 text-sm text-strong" title={s.registerNumber || s.email}>
              {s.name}
              <button type="button" className="rounded p-1 text-muted hover:bg-subtle hover:text-danger" aria-label={`Remove ${s.name}`}
                onClick={() => onChange(chosen.filter((c) => c.id !== s.id))}>
                <X className="h-3.5 w-3.5" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <SearchInput value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Add by name, email, or register number" maxLength={100}
        onKeyDown={(e) => { if (e.key === 'Enter') e.preventDefault() }} />
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
      {!error && found && matches.length === 0 && <p className="text-sm text-secondary">No other students match.</p>}
      {!error && matches.length > 0 && (
        <ul className="divide-y divide-border rounded-lg border border-border" aria-label="Matching students">
          {matches.slice(0, shownResults).map((s) => (
            <li key={s.id}>
              <button type="button" className="flex w-full flex-wrap justify-between gap-2 px-3 py-2 text-left text-sm hover:bg-subtle"
                onClick={() => onChange([...chosen, { id: s.id, name: s.name, email: s.email, registerNumber: s.registerNumber }])}>
                <span className="font-medium text-strong">{s.name}</span>
                <span className="text-secondary">{s.registerNumber || s.email}</span>
              </button>
            </li>
          ))}
          {matches.length > shownResults && <li className="px-3 py-2 text-xs text-muted">{matches.length - shownResults} more. Type more to narrow the search.</li>}
        </ul>
      )}
    </div>
  )
}
