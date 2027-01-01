import { ArrowLeft, ExternalLink } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ErrorState, LoadingSkeleton } from '../../components/ui/Feedback'
import { ProgressBar } from '../../components/ui/ProgressBar'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/Toast'
import { kinds, progressOf, sections } from '../../lib/materials'
import { errorMessage } from '../../services/api'
import { materialsApi } from '../../services/materials'
import type { MaterialLevel } from '../../types/materials'

// One level of the library: its materials by section, each with a tick the
// server remembers.
export function MaterialDetailPage() {
  const levelId = Number(useParams().levelId)
  const { notify } = useToast()
  const [level, setLevel] = useState<MaterialLevel | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState<number[]>([])
  const load = useCallback(() => {
    setError('')
    materialsApi.library().then((levels) => {
      const found = levels.find((l) => l.id === levelId)
      if (found) setLevel(found)
      else setError('This level has no learning materials.')
    }).catch((err) => setError(errorMessage(err, 'The learning materials could not be loaded.')))
  }, [levelId])
  useEffect(load, [load])

  const mark = async (materialId: number, completed: boolean) => {
    setBusy((ids) => [...ids, materialId])
    try {
      await materialsApi.setCompleted(materialId, completed)
      setLevel((l) => l && { ...l, materials: l.materials.map((m) => m.id === materialId ? { ...m, completed } : m) })
    } catch (err) {
      notify(errorMessage(err, 'Your progress could not be saved.'), 'error')
    } finally {
      setBusy((ids) => ids.filter((id) => id !== materialId))
    }
  }

  if (error) return <ErrorState message={error} onRetry={load} />
  if (!level) return <LoadingSkeleton rows={5} />
  const { done, total, percent } = progressOf(level)

  return (
    <div className="space-y-6">
      <Link to="/student/learning" className="inline-flex items-center gap-2 text-sm font-semibold text-secondary hover:text-primary">
        <ArrowLeft className="h-4 w-4" />Learning materials
      </Link>
      <section className="surface grid gap-6 p-5 sm:p-7 lg:grid-cols-[1fr_280px]">
        <div>
          <StatusBadge tone="info">Level {level.number}</StatusBadge>
          <h2 className="page-heading mt-3">{level.title}</h2>
          {level.prerequisites && <p className="mt-2 text-secondary">Before you start: {level.prerequisites}</p>}
          {level.description && (
            <details className="mt-4" open>
              <summary className="cursor-pointer font-semibold text-strong">Syllabus</summary>
              <p className="mt-2 max-w-3xl whitespace-pre-line text-sm leading-7 text-secondary">{level.description}</p>
            </details>
          )}
        </div>
        <div className="self-start rounded-lg border border-border bg-app p-4">
          <ProgressBar value={percent} label="Your progress" />
          <p className="mt-3 text-sm text-secondary">{done} of {total} done</p>
        </div>
      </section>
      {sections.map((section) => {
        const items = level.materials.filter((m) => m.section === section.id)
        if (!items.length) return null
        return (
          <section key={section.id} aria-labelledby={`section-${section.id}`} className="surface">
            <div className="border-b border-border p-4 sm:px-5">
              <h3 id={`section-${section.id}`} className="font-semibold text-strong">{section.label}</h3>
              <p className="mt-0.5 text-sm text-secondary">{section.hint}</p>
            </div>
            <ul className="divide-y divide-border">
              {items.map((m) => (
                <li key={m.id} className="flex items-center gap-4 px-4 py-3 sm:px-5">
                  <input
                    type="checkbox"
                    className="h-5 w-5 shrink-0 cursor-pointer accent-primary"
                    aria-label={`Done: ${m.title}`}
                    checked={m.completed}
                    disabled={busy.includes(m.id)}
                    onChange={(e) => void mark(m.id, e.target.checked)}
                  />
                  <a href={m.url} target="_blank" rel="noopener noreferrer" className="min-w-0 flex-1 font-medium text-strong hover:text-primary">
                    <span className="break-words">{m.title}</span>
                    <ExternalLink className="ml-1.5 inline h-3.5 w-3.5 text-muted" aria-hidden="true" />
                  </a>
                  <StatusBadge>{kinds[m.kind]}</StatusBadge>
                </li>
              ))}
            </ul>
          </section>
        )
      })}
      {level.materials.length === 0 && <p className="surface p-5 text-secondary">Materials for this level are coming soon.</p>}
    </div>
  )
}
