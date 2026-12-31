import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Drawer } from '../../components/ui/Drawer'
import { EmptyState, ErrorState, LoadingSkeleton } from '../../components/ui/Feedback'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/Toast'
import { MaterialForm, MaterialLevelForm } from '../../features/learning/MaterialForms'
import { kinds, sections } from '../../lib/materials'
import { errorMessage } from '../../services/api'
import { materialsApi } from '../../services/materials'
import type { Material, MaterialLevel } from '../../types/materials'

type Editing = { kind: 'level'; level?: MaterialLevel } | { kind: 'material'; level: MaterialLevel; material?: Material } | null
type Deleting = { kind: 'level'; level: MaterialLevel } | { kind: 'material'; material: Material } | null

// The learning library. Its levels are separate from the test levels.
export function MaterialsPage() {
  const [levels, setLevels] = useState<MaterialLevel[] | null>(null)
  const [error, setError] = useState('')
  const [editing, setEditing] = useState<Editing>(null)
  const [deleting, setDeleting] = useState<Deleting>(null)
  const { notify } = useToast()
  const closeEditor = useCallback(() => setEditing(null), [])
  const cancelDelete = useCallback(() => setDeleting(null), [])
  const load = () => {
    setError('')
    materialsApi.all().then(setLevels).catch((err) => setError(errorMessage(err, 'The learning materials could not be loaded.')))
  }
  useEffect(load, [])

  // run keeps the form open when saving fails, so nothing typed is lost.
  const run = async (action: () => Promise<MaterialLevel[]>, done: string) => {
    try {
      setLevels(await action())
      setEditing(null)
      notify(done)
    } catch (err) {
      notify(errorMessage(err), 'error')
    }
  }

  if (error) return <ErrorState message={error} onRetry={load} />
  if (!levels) return <LoadingSkeleton rows={4} />
  const nextNumber = Math.max(0, ...levels.map((l) => l.number)) + 1

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="eyebrow">Learning library</p>
          <h2 className="page-heading">Learning Materials</h2>
          <p className="mt-2 max-w-2xl text-secondary">What students study from. These levels are separate from the test levels: adding, changing or deleting one here never affects a test.</p>
        </div>
        <Button onClick={() => setEditing({ kind: 'level' })}><Plus className="h-4 w-4" />Add level</Button>
      </div>

      {levels.length === 0 && <EmptyState title="No materials yet" description="Add a level, then add materials to it." />}
      {levels.map((level) => (
        <section key={level.id} className="surface" aria-label={`Level ${level.number}: ${level.title}`}>
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border p-4 sm:px-5">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <StatusBadge tone="info">Level {level.number}</StatusBadge>
                <StatusBadge tone={level.published ? 'success' : 'neutral'}>{level.published ? 'Shown to students' : 'Hidden'}</StatusBadge>
                <span className="text-sm text-secondary">{level.materials.length} materials</span>
              </div>
              <h3 className="mt-2 text-lg font-semibold text-strong">{level.title}</h3>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button variant="ghost" onClick={() => setDeleting({ kind: 'level', level })}><Trash2 className="h-4 w-4" />Delete level</Button>
              <Button variant="secondary" onClick={() => setEditing({ kind: 'level', level })}><Pencil className="h-4 w-4" />Edit level</Button>
              <Button onClick={() => setEditing({ kind: 'material', level })}><Plus className="h-4 w-4" />Add material</Button>
            </div>
          </div>
          {level.materials.length === 0 && <p className="p-5 text-sm text-secondary">Nothing here yet.</p>}
          {sections.map((section) => {
            const items = level.materials.filter((m) => m.section === section.id)
            if (!items.length) return null
            return (
              <div key={section.id} className="border-b border-border px-4 py-3 last:border-0 sm:px-5">
                <h4 className="text-xs font-semibold uppercase tracking-wider text-muted">{section.label}</h4>
                <ul className="mt-1 divide-y divide-border">
                  {items.map((m) => (
                    <li key={m.id} className="flex items-center gap-3 py-2">
                      <div className="min-w-0 flex-1">
                        <p className="font-medium text-strong">{m.title}</p>
                        <a href={m.url} target="_blank" rel="noopener noreferrer" className="block truncate text-sm text-secondary hover:text-primary">{m.url}</a>
                      </div>
                      <StatusBadge>{kinds[m.kind]}</StatusBadge>
                      <Button variant="ghost" aria-label={`Edit ${m.title}`} onClick={() => setEditing({ kind: 'material', level, material: m })}><Pencil className="h-4 w-4" /></Button>
                      <Button variant="ghost" aria-label={`Delete ${m.title}`} onClick={() => setDeleting({ kind: 'material', material: m })}><Trash2 className="h-4 w-4" /></Button>
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}
        </section>
      ))}

      <Drawer
        open={editing !== null}
        title={editing?.kind === 'material' ? (editing.material ? 'Edit material' : `Add material to Level ${editing.level.number}`) : editing?.level ? `Edit Level ${editing.level.number}` : 'Add level'}
        onClose={closeEditor}
      >
        {editing?.kind === 'level' && (
          <MaterialLevelForm
            initial={editing.level
              ? { number: editing.level.number, title: editing.level.title, prerequisites: editing.level.prerequisites, description: editing.level.description, published: editing.level.published }
              : { number: nextNumber, title: '', prerequisites: '', description: '', published: false }}
            onSubmit={(input) => {
              const { level } = editing
              return run(() => level ? materialsApi.updateLevel(level.id, input) : materialsApi.createLevel(input), level ? 'Level saved.' : 'Level added.')
            }}
          />
        )}
        {editing?.kind === 'material' && (
          <MaterialForm
            initial={editing.material
              ? { title: editing.material.title, url: editing.material.url, section: editing.material.section, kind: editing.material.kind }
              : { title: '', url: '', section: 'official', kind: 'video' }}
            onSubmit={(input) => {
              const { level, material } = editing
              return run(() => material ? materialsApi.updateMaterial(material.id, input) : materialsApi.createMaterial(level.id, input), material ? 'Material saved.' : 'Material added.')
            }}
          />
        )}
      </Drawer>

      <ConfirmDialog
        open={deleting !== null}
        tone="danger"
        title={deleting?.kind === 'level' ? `Delete Level ${deleting.level.number}?` : 'Delete this material?'}
        description={deleting?.kind === 'level'
          ? `This removes "${deleting.level.title}", its ${deleting.level.materials.length} materials and students' progress on them. The test level and its results are not affected.`
          : `This removes "${deleting?.material.title ?? ''}" and students' progress on it.`}
        confirmLabel="Delete"
        onCancel={cancelDelete}
        onConfirm={async () => {
          if (!deleting) return
          await run(() => deleting.kind === 'level' ? materialsApi.removeLevel(deleting.level.id) : materialsApi.removeMaterial(deleting.material.id), deleting.kind === 'level' ? 'Level deleted.' : 'Material deleted.')
          setDeleting(null)
        }}
      />
    </div>
  )
}
