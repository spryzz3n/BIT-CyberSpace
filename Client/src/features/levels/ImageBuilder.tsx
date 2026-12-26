import { FileUp } from 'lucide-react'
import { useRef, useState } from 'react'
import { Button } from '../../components/ui/Button'
import { BusyLabel } from '../../components/ui/Feedback'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { usePolling } from '../../hooks/usePolling'
import { formatDateTime } from '../../lib/format'
import { errorMessage } from '../../services/api'
import { buildsApi } from '../../services/builds'
import type { LabBuild } from '../../types/builds'

// ImageBuilder uploads a .zip for the server to build into a lab image, and
// follows the recent builds. Builds continue when the form is closed.
export function ImageBuilder({ onUse }: { onUse: (image: string) => void }) {
  const { data, error, refresh } = usePolling(buildsApi.list, 3000)
  const [name, setName] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  const input = useRef<HTMLInputElement>(null)

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true)
    setProblem('')
    try {
      await action()
      await refresh()
      return true
    } catch (err) {
      setProblem(errorMessage(err))
      return false
    } finally {
      setBusy(false)
    }
  }

  const upload = async () => {
    if (!file) return
    if (await run(() => buildsApi.create(name, file))) {
      setFile(null)
      if (input.current) input.current.value = ''
    }
  }

  if (data && !data.available) {
    return <p className="text-sm text-warning">Docker is not connected, so images cannot be built.</p>
  }

  return (
    <div className="space-y-4 rounded-lg border border-border p-4">
      <p className="text-xs text-secondary">
        Upload a .zip with a <span className="font-mono">Dockerfile</span> and the files it needs, up to 100 MB. A{' '}
        <span className="font-mono">docker-compose.yml</span> with one service may set the build folder, arguments and environment.
      </p>
      {/* Not a <form>: this sits inside the question's form. */}
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="text-xs font-semibold text-secondary">
          Image name
          <input className="input mt-1 font-mono" maxLength={60} value={name} placeholder="e.g. web-login" autoComplete="off" spellCheck={false}
            onKeyDown={(e) => { if (e.key === 'Enter') e.preventDefault() }}
            onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="text-xs font-semibold text-secondary">
          Lab files (.zip)
          <input ref={input} className="input mt-1" type="file" accept=".zip,application/zip"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
        </label>
      </div>
      <Button variant="secondary" type="button" disabled={busy || !name.trim() || !file} onClick={() => void upload()}>
        {busy ? <BusyLabel>Working</BusyLabel> : <><FileUp className="h-4 w-4" />Upload and build</>}
      </Button>
      {(problem || error) && <p role="alert" className="text-sm text-danger">{problem || error}</p>}

      {data && data.builds.length > 0 && (
        <div>
          <h4 className="text-xs font-semibold uppercase tracking-wide text-secondary">Recent builds</h4>
          <ul className="mt-2 divide-y divide-border">
            {data.builds.map((build) => (
              <BuildRow key={build.id} build={build} waiting={data.waitingForTest} busy={busy}
                onUse={() => onUse(build.image)}
                onRetry={() => void run(() => buildsApi.retry(build.id))}
                onDelete={() => void run(() => buildsApi.remove(build.id))} />
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}

function BuildRow({ build, waiting, busy, onUse, onRetry, onDelete }: {
  build: LabBuild
  waiting: boolean
  busy: boolean
  onUse: () => void
  onRetry: () => void
  onDelete: () => void
}) {
  const [open, setOpen] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const badge = {
    queued: { label: waiting ? 'Waiting for the test to finish' : 'Queued', tone: 'neutral' },
    running: { label: 'Building', tone: 'info' },
    succeeded: { label: 'Ready', tone: 'success' },
    failed: { label: 'Failed', tone: 'danger' },
  } as const

  return (
    <li className="space-y-2 py-3" aria-label={build.image}>
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-sm text-strong">{build.image}</span>
        <StatusBadge tone={badge[build.status].tone}>{badge[build.status].label}</StatusBadge>
        <span className="text-xs text-muted">{build.createdBy}, {formatDateTime(build.createdAt)}</span>
      </div>
      {build.error && <p className="whitespace-pre-line break-words text-sm text-danger">{build.error}</p>}
      <div className="flex flex-wrap gap-2">
        {build.status === 'succeeded' && <Button type="button" onClick={onUse}>Use this image</Button>}
        {build.status === 'failed' && <Button variant="secondary" type="button" disabled={busy} onClick={onRetry}>Retry</Button>}
        {build.status !== 'queued' && (
          <Button variant="ghost" type="button" aria-expanded={open} onClick={() => setOpen((o) => !o)}>{open ? 'Hide log' : 'Show log'}</Button>
        )}
        {build.status !== 'running' && !build.inUse && (
          confirming ? (
            <>
              <Button variant="danger" type="button" disabled={busy} onClick={() => { setConfirming(false); onDelete() }}>Delete for good</Button>
              <Button variant="ghost" type="button" onClick={() => setConfirming(false)}>Keep</Button>
            </>
          ) : (
            <Button variant="ghost" type="button" disabled={busy} onClick={() => setConfirming(true)}>Delete</Button>
          )
        )}
        {build.inUse && <span className="self-center text-xs text-muted">Used by a question</span>}
      </div>
      {/* Remounted when the status changes, to load the final log. */}
      {open && build.status !== 'queued' && <BuildLog key={build.status} build={build} />}
    </li>
  )
}

const finishedLogRefresh = 60_000

function BuildLog({ build }: { build: LabBuild }) {
  const { data, error } = usePolling(() => buildsApi.get(build.id), build.status === 'running' ? 2000 : finishedLogRefresh)
  return (
    <pre tabIndex={0} aria-label={`Log of ${build.image}`}
      className="max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-slate-950 p-3 font-mono text-xs text-slate-100">
      {data ? data.log || 'No output yet.' : error || 'Loading the log…'}
    </pre>
  )
}
