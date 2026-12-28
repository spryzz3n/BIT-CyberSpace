import { useCallback, useEffect, useState } from 'react'
import { Button } from '../../components/ui/Button'
import { Drawer } from '../../components/ui/Drawer'
import { EmptyState, ErrorState, LoadingSkeleton } from '../../components/ui/Feedback'
import { SearchInput } from '../../components/ui/SearchInput'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { LabOutputView } from '../../features/labs/LabOutputView'
import { usePolling } from '../../hooks/usePolling'
import { labLabel } from '../../lib/assessment'
import { formatDateTime } from '../../lib/format'
import { labsApi } from '../../services/labs'
import type { LabRecord } from '../../types/labs'

const isActive = (lab: LabRecord) => lab.status !== 'stopped' && lab.status !== 'failed'

function labStatus(lab: LabRecord) {
  return lab.status === 'stopping' ? { label: 'Stopping', tone: 'warning' as const } : labLabel(lab.status)
}

export function LabsPage() {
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
        <p className="eyebrow">Student labs</p>
        <h2 className="page-heading">Labs</h2>
        <p className="mt-2 max-w-2xl text-secondary">
          See what each lab prints while it runs, and the saved output of labs that have ended.
        </p>
      </div>
      <SearchInput value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search by student name, email, or register number" maxLength={100} />
      {/* Remounted per search, so a slow older answer cannot replace a newer one. */}
      <LabLists key={applied} search={applied} />
    </div>
  )
}

function LabLists({ search }: { search: string }) {
  const { data, error, refresh } = usePolling(() => labsApi.list(search), 5000)
  const [opened, setOpened] = useState<LabRecord | null>(null)
  const close = useCallback(() => setOpened(null), [])

  if (!data) return error ? <ErrorState message={error} onRetry={() => void refresh()} /> : <LoadingSkeleton rows={4} />

  // The list keeps refreshing, so an open lab's status stays current.
  const current = opened && (data.find((lab) => lab.id === opened.id) ?? opened)
  const running = data.filter(isActive)
  const finished = data.filter((lab) => !isActive(lab))
  return (
    <>
      {error && <p role="alert" className="text-sm text-danger">{error} Showing the last known state.</p>}
      <LabTable title="Running now" labs={running} onOpen={setOpened}
        empty={{ title: 'No labs running', description: search ? 'No running lab matches this search.' : 'Labs appear here when a test starts.' }} />
      <LabTable title="Finished" labs={finished} onOpen={setOpened}
        empty={{ title: 'No finished labs', description: search ? 'No finished lab matches this search.' : 'Labs that have ended appear here.' }} />
      <Drawer
        open={Boolean(current)}
        width="max-w-4xl"
        title={current ? `Output of lab #${current.id}` : ''}
        description={current ? [current.student, current.level, current.questionCode].filter(Boolean).join(' · ') : ''}
        onClose={close}
      >
        {current && (
          // Remounted when the lab ends, to load its saved output.
          <LabOutputView key={`${current.id}-${isActive(current)}`} lab={current} active={isActive(current)} status={labStatus(current)} />
        )}
      </Drawer>
    </>
  )
}

function LabTable({ title, labs, empty, onOpen }: {
  title: string
  labs: LabRecord[]
  empty: { title: string; description: string }
  onOpen: (lab: LabRecord) => void
}) {
  return (
    <section className="surface" aria-label={title}>
      <h3 className="border-b border-border p-4 font-semibold text-strong sm:px-5">
        {title} <span className="font-normal text-muted">({labs.length})</span>
      </h3>
      <div className="p-4 sm:p-5">
        {labs.length === 0 ? (
          <EmptyState {...empty} />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[820px] text-left text-sm">
              <thead className="text-xs uppercase tracking-wide text-muted">
                <tr>
                  <th className="pb-3 font-semibold">Student</th>
                  <th className="pb-3 font-semibold">Question</th>
                  <th className="pb-3 font-semibold">Lab</th>
                  <th className="pb-3 font-semibold">Status</th>
                  <th className="pb-3 font-semibold">Started</th>
                  <th className="pb-3"><span className="sr-only">Output</span></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {labs.map((lab) => {
                  const status = labStatus(lab)
                  return (
                    <tr key={lab.id}>
                      <td className="py-3 pr-3">
                        <p className="font-medium text-strong">{lab.student}</p>
                        <p className="text-xs text-secondary">{lab.registerNumber || lab.email}</p>
                      </td>
                      <td className="py-3 pr-3 text-secondary">
                        {lab.level}
                        {lab.questionCode && <p className="font-mono text-xs">{lab.questionCode}</p>}
                      </td>
                      <td className="py-3 pr-3 font-mono text-xs text-secondary">
                        <p>{lab.image || '—'}</p>
                        <p>{lab.ip}</p>
                      </td>
                      <td className="py-3 pr-3">
                        <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
                        {lab.error && <p className="mt-1 max-w-xs break-words text-xs text-danger">{lab.error}</p>}
                      </td>
                      <td className="whitespace-nowrap py-3 pr-3 text-secondary">
                        {formatDateTime(lab.createdAt)}
                        {lab.stoppedAt && <p className="text-xs text-muted">Ended {formatDateTime(lab.stoppedAt)}</p>}
                      </td>
                      <td className="py-3 text-right">
                        {lab.hasOutput ? (
                          <Button variant="secondary" aria-label={`View output of ${lab.student}'s lab #${lab.id}`} onClick={() => onOpen(lab)}>View output</Button>
                        ) : (
                          <span className="text-xs text-muted">No saved output</span>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </section>
  )
}
