import { ChevronRight } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { EmptyState, ErrorState, LoadingSkeleton } from '../../components/ui/Feedback'
import { SearchInput } from '../../components/ui/SearchInput'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { usePolling } from '../../hooks/usePolling'
import { attemptOutcome } from '../../lib/assessment'
import { formatDateTime } from '../../lib/format'
import { logsApi } from '../../services/logs'
import type { AttemptRecord } from '../../types/logs'

// Every attempt under its student. An attempt opens its own page, where each
// lab keeps its own log.
export function LogsPage() {
  const [search, setSearch] = useState('')
  const [applied, setApplied] = useState('')

  // The server filters; a short pause avoids a request per keystroke.
  useEffect(() => {
    const timer = window.setTimeout(() => setApplied(search.trim()), 250)
    return () => window.clearTimeout(timer)
  }, [search])

  return (
    <div className="space-y-6">
      <div>
        <p className="eyebrow">Student activity</p>
        <h2 className="page-heading">Log analysis</h2>
        <p className="mt-2 max-w-2xl text-secondary">
          What happened in each attempt, and the saved log of each of its labs. The newest 200 attempts are listed; search for a student to find older ones.
        </p>
      </div>
      <SearchInput value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search by student name, email, or register number" maxLength={100} />
      {/* Remounted per search, so a slow older answer cannot replace a newer one. */}
      <Students key={applied} search={applied} />
    </div>
  )
}

function Students({ search }: { search: string }) {
  const { data, error, refresh } = usePolling(() => logsApi.attempts(search), 15_000)
  if (!data) return error ? <ErrorState message={error} onRetry={() => void refresh()} /> : <LoadingSkeleton rows={4} />
  if (data.length === 0) {
    return <EmptyState title="No attempts" description={search ? 'No student with an attempt matches this search.' : 'Attempts appear here when a test starts.'} />
  }

  // Newest attempt first, so students are in order of their latest one.
  const students = new Map<string, AttemptRecord[]>()
  for (const attempt of data) students.set(attempt.studentId, [...(students.get(attempt.studentId) ?? []), attempt])

  return (
    <>
      {error && <p role="alert" className="text-sm text-danger">{error} Showing the last known state.</p>}
      {[...students.values()].map((attempts) => {
        const { studentId, student, registerNumber, email } = attempts[0]
        return (
          <section key={studentId} className="surface" aria-label={student}>
            <header className="border-b border-border p-4 sm:px-5">
              <h3 className="font-semibold text-strong">{student}</h3>
              <p className="text-sm text-secondary">{[registerNumber, email].filter(Boolean).join(' · ')}</p>
            </header>
            <ul className="divide-y divide-border">
              {attempts.map((attempt) => {
                const outcome = attemptOutcome(attempt)
                return (
                  <li key={attempt.id}>
                    <Link to={`/admin/logs/${attempt.id}`} className="flex flex-wrap items-center gap-x-5 gap-y-2 p-4 text-sm text-secondary hover:bg-subtle sm:px-5">
                      <span className="min-w-44 flex-1">
                        <span className="block font-medium text-strong">{attempt.level} · attempt #{attempt.id}</span>
                        {formatDateTime(attempt.startedAt ?? undefined)}
                      </span>
                      <StatusBadge tone={outcome.tone}>{outcome.label}</StatusBadge>
                      <span>{attempt.score} / {attempt.maxScore} marks</span>
                      <span>{attempt.correct} of {attempt.submissions} answers right</span>
                      <span>{attempt.labs === 0 ? 'No labs' : `${attempt.savedLogs} of ${attempt.labs} lab logs saved`}</span>
                      <ChevronRight className="h-4 w-4 text-muted" aria-hidden="true" />
                    </Link>
                  </li>
                )
              })}
            </ul>
          </section>
        )
      })}
    </>
  )
}
