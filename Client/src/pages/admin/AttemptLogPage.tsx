import { ArrowLeft, Download } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { EmptyState, ErrorState, LoadingSkeleton } from '../../components/ui/Feedback'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { LabOutputView } from '../../features/labs/LabOutputView'
import { usePolling } from '../../hooks/usePolling'
import { attemptOutcome, type Tone } from '../../lib/assessment'
import { formatDateTime } from '../../lib/format'
import { isActiveLab, labRecordStatus } from '../../lib/labs'
import { logsApi } from '../../services/logs'
import type { Activity, AttemptLog } from '../../types/logs'

export function AttemptLogPage() {
  const id = Number(useParams().attemptId)
  return (
    <div className="space-y-6">
      <Link to="/admin/logs" className="inline-flex items-center gap-2 text-sm font-semibold text-secondary hover:text-primary">
        <ArrowLeft className="h-4 w-4" />
        Log analysis
      </Link>
      {Number.isInteger(id) && id > 0 ? <AttemptDetails key={id} id={id} /> : <ErrorState message="This attempt does not exist." />}
    </div>
  )
}

function AttemptDetails({ id }: { id: number }) {
  const { data, error, refresh } = usePolling(() => logsApi.attempt(id), 10_000)
  if (!data) return error ? <ErrorState message={error} onRetry={() => void refresh()} /> : <LoadingSkeleton rows={5} />
  const outcome = attemptOutcome(data)
  return (
    <>
      <div>
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge tone="info">{data.level}</StatusBadge>
          <StatusBadge tone={outcome.tone}>{outcome.label}</StatusBadge>
        </div>
        <h2 className="page-heading mt-2">{data.student} · attempt #{data.id}</h2>
        <p className="mt-1 text-secondary">{[data.registerNumber, data.email].filter(Boolean).join(' · ')}</p>
        <p className="mt-1 text-sm text-secondary">
          {formatDateTime(data.startedAt ?? undefined)}{data.endedAt && ` to ${formatDateTime(data.endedAt)}`} · {data.score} / {data.maxScore} marks · {data.correct} of {data.submissions} answers right
        </p>
      </div>
      {error && <p role="alert" className="text-sm text-danger">{error} Showing the last known state.</p>}
      <LabLogs attempt={data} />
      <ActivityList activity={data.activity} />
    </>
  )
}

// One log at a time, so the labs of an attempt are never mixed.
function LabLogs({ attempt }: { attempt: AttemptLog }) {
  const labs = attempt.labRecords
  const [chosen, setChosen] = useState<number | null>(null)
  const lab = labs.find((l) => l.id === chosen) ?? labs[0]
  return (
    <section className="surface" aria-label="Lab logs">
      <h3 className="border-b border-border p-4 font-semibold text-strong sm:px-5">Lab logs</h3>
      <div className="space-y-4 p-4 sm:p-5">
        {!lab ? (
          <EmptyState title="No labs" description="None of this attempt's questions had a lab." />
        ) : (
          <>
            <div className="flex flex-wrap items-center gap-2">
              {labs.map((l) => (
                <button key={l.id} type="button" aria-pressed={l.id === lab.id} onClick={() => setChosen(l.id)}
                  className={`min-h-10 rounded-lg border px-3 text-sm font-semibold ${l.id === lab.id ? 'border-primary bg-primary-light text-primary-dark' : 'border-border text-secondary hover:bg-subtle'}`}>
                  <span className="font-mono">{l.questionCode || 'lab'}</span> · lab #{l.id}
                </button>
              ))}
              {lab.logSaved && (
                <a href={logsApi.downloadUrl(lab.id)} download={`${attempt.registerNumber || attempt.student}-attempt-${attempt.id}-${lab.questionCode || 'lab'}-${lab.id}.log`}
                  className="ml-auto inline-flex min-h-10 items-center gap-2 rounded-lg border border-border px-3 text-sm font-semibold text-strong hover:bg-subtle">
                  <Download className="h-4 w-4" />Download log
                </a>
              )}
            </div>
            {lab.error && <p className="text-sm text-danger">{lab.error}</p>}
            {lab.hasOutput ? (
              <div className="h-[32rem]">
                <LabOutputView key={`${lab.id}-${isActiveLab(lab)}`} lab={lab} active={isActiveLab(lab)} status={labRecordStatus(lab)} />
              </div>
            ) : (
              <EmptyState title="No saved log" description="This lab printed nothing, or its log was deleted after the 30 days logs are kept." />
            )}
          </>
        )}
      </div>
    </section>
  )
}

function describe(a: Activity): { label: string; tone: Tone; text: string } {
  const by = a.by ? `by ${a.by}` : ''
  const withReason = [by, a.detail].filter(Boolean).join(': ')
  switch (a.type) {
    case 'answer':
      return a.correct
        ? { label: 'Right answer', tone: 'success', text: `${a.detail ?? ''} (+${a.points})` }
        : { label: 'Wrong answer', tone: 'danger', text: a.detail ?? '' }
    case 'lab_started': return { label: 'Lab requested', tone: 'info', text: '' }
    case 'lab_stopped': return { label: 'Lab stopped', tone: 'neutral', text: '' }
    case 'lab_failed': return { label: 'Lab failed', tone: 'danger', text: a.detail ?? '' }
    case 'started': return { label: 'Test started', tone: 'info', text: withReason }
    case 'submitted': return { label: 'Test finished', tone: 'info', text: withReason }
    case 'expired': return { label: 'Time ran out', tone: 'warning', text: withReason }
    case 'ended': return { label: 'Test ended', tone: 'warning', text: withReason }
    case 'revoked': return { label: 'Test revoked', tone: 'danger', text: withReason }
    default: return { label: a.type, tone: 'neutral', text: withReason }
  }
}

const clock = new Intl.DateTimeFormat('en-IN', { timeStyle: 'medium' })

function ActivityList({ activity }: { activity: Activity[] }) {
  return (
    <section className="surface" aria-label="Activity">
      <div className="border-b border-border p-4 sm:px-5">
        <h3 className="font-semibold text-strong">Activity</h3>
        <p className="mt-0.5 text-sm text-secondary">In your local time. What a student typed is not stored, only whether it was right.</p>
      </div>
      {activity.length === 0 ? <p className="p-5 text-sm text-secondary">Nothing was recorded for this attempt.</p> : (
        <ol className="divide-y divide-border">
          {activity.map((a, i) => {
            const { label, tone, text } = describe(a)
            return (
              <li key={i} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 text-sm text-secondary sm:px-5">
                <time dateTime={a.at} title={formatDateTime(a.at)} className="w-24 shrink-0 tabular-nums">{clock.format(new Date(a.at))}</time>
                <StatusBadge tone={tone}>{label}</StatusBadge>
                {a.question && <span className="font-mono text-strong">{a.question}</span>}
                {text && <span className="min-w-0 break-words">{text}</span>}
              </li>
            )
          })}
        </ol>
      )}
    </section>
  )
}
