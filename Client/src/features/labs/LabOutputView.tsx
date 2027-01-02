import { useLayoutEffect, useRef, useState } from 'react'
import { SearchInput } from '../../components/ui/SearchInput'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { usePolling } from '../../hooks/usePolling'
import { labsApi } from '../../services/labs'
import type { LabRecord } from '../../types/labs'

const liveRefresh = 2000
const savedRefresh = 60_000
/** How close to the end counts as reading the newest output. */
const nearEnd = 40

interface Props {
  lab: LabRecord
  active: boolean
  status: { label: string; tone: 'neutral' | 'info' | 'success' | 'warning' | 'danger' }
}

export function LabOutputView({ lab, active, status }: Props) {
  const { data, error } = usePolling(() => labsApi.output(lab.id), active ? liveRefresh : savedRefresh)
  const panel = useRef<HTMLPreElement>(null)
  const follow = useRef(true)

  // Keeps the newest output in view, unless the reader scrolled up.
  const [filter, setFilter] = useState('')
  const term = filter.trim().toLowerCase()
  const lines = (data?.text ?? '').split('\n').filter((line) => line && (!term || line.toLowerCase().includes(term)))
  const text = term ? lines.join('\n') : data?.text
  useLayoutEffect(() => {
    if (follow.current && panel.current) panel.current.scrollTop = panel.current.scrollHeight
  }, [text])

  const empty = active ? 'This lab has not printed anything yet.' : 'No output is saved for this lab.'
  return (
    <div className="flex h-full flex-col gap-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-secondary">
        <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
        {lab.image && <span className="font-mono text-xs">{lab.image}</span>}
        {lab.ip && <span className="font-mono text-xs">{lab.ip}</span>}
        <span className="ml-auto text-xs">{data?.live ? 'Live, updates every 2 seconds · times in UTC' : data && !active ? 'Saved output · times in UTC' : ''}</span>
      </div>
      {data?.exitCode != null && (
        <p role="alert" className="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700">
          The lab&apos;s program has stopped (exit code {data.exitCode}), so the student cannot use it.
        </p>
      )}
      {data && error && <p role="alert" className="text-sm text-danger">{error} Showing the last output.</p>}
      {data?.truncated && <p className="text-xs text-muted">This lab printed a lot. Only the most recent output is shown.</p>}
      {data?.text && (
        <div className="flex flex-wrap items-center gap-3">
          <SearchInput className="min-w-52 flex-1" value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Show only lines containing…" />
          <span role="status" className="text-sm text-secondary">{lines.length} {term ? 'matching ' : ''}lines</span>
        </div>
      )}
      <pre
        ref={panel}
        tabIndex={0}
        aria-label={`Output of lab ${lab.id}`}
        onScroll={(e) => {
          const el = e.currentTarget
          follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < nearEnd
        }}
        className="min-h-64 flex-1 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-slate-950 p-3 font-mono text-xs leading-relaxed text-slate-100"
      >
        {data ? text || (term ? 'No line contains this.' : empty) : error || 'Loading the output…'}
      </pre>
    </div>
  )
}
