import { ArrowRight, BookOpen, CheckCircle2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { EmptyState, ErrorState, LoadingSkeleton } from '../../components/ui/Feedback'
import { ProgressBar } from '../../components/ui/ProgressBar'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { progressOf } from '../../lib/materials'
import { errorMessage } from '../../services/api'
import { materialsApi } from '../../services/materials'
import type { MaterialLevel } from '../../types/materials'

export function LearningPage() {
  const [levels, setLevels] = useState<MaterialLevel[] | null>(null)
  const [error, setError] = useState('')
  const load = () => {
    setError('')
    materialsApi.library().then(setLevels).catch((err) => setError(errorMessage(err, 'The learning materials could not be loaded.')))
  }
  useEffect(load, [])

  return (
    <div className="space-y-6">
      <div>
        <p className="eyebrow">Student learning</p>
        <h2 className="page-heading">Build skills before your next assessment</h2>
        <p className="mt-2 max-w-2xl text-secondary">Study each level's materials and tick them off as you finish. Your progress is saved.</p>
      </div>
      {error ? (
        <ErrorState message={error} onRetry={load} />
      ) : !levels ? (
        <LoadingSkeleton rows={3} />
      ) : levels.length === 0 ? (
        <EmptyState title="No materials yet" description="Learning materials will appear here once they are published." />
      ) : (
        <ul className="grid gap-5 lg:grid-cols-2">
          {levels.map((level) => {
            const { done, total, percent } = progressOf(level)
            const to = `/student/learning/${level.id}`
            return (
              <li key={level.id} className="surface flex flex-col p-5">
                <div><StatusBadge tone="info">Level {level.number}</StatusBadge></div>
                <h3 className="mt-3 text-lg font-semibold text-strong"><Link className="hover:text-primary" to={to}>{level.title}</Link></h3>
                {level.prerequisites && <p className="mt-1 text-sm text-secondary">Before you start: {level.prerequisites}</p>}
                <p className="mt-2 flex items-center gap-1.5 text-sm text-secondary"><BookOpen className="h-4 w-4" />{level.materials.length} materials</p>
                <div className="mt-auto pt-5">
                  <ProgressBar value={percent} label={total ? `${done} of ${total} done` : 'Nothing to complete yet'} />
                  <Link to={to} className="mt-4 inline-flex min-h-10 items-center justify-center gap-2 rounded-lg border border-border px-3 text-sm font-semibold text-strong hover:bg-subtle">
                    {total > 0 && done === total ? <><CheckCircle2 className="h-4 w-4 text-success" />Review</> : <>{done ? 'Continue' : 'Start'}<ArrowRight className="h-4 w-4" /></>}
                  </Link>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
