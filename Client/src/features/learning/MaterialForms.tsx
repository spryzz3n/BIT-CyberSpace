import { useState, type FormEvent, type ReactNode } from 'react'
import { Button } from '../../components/ui/Button'
import { BusyLabel } from '../../components/ui/Feedback'
import { kinds, sections } from '../../lib/materials'
import type { MaterialInput, MaterialKind, MaterialLevelInput, MaterialSection } from '../../types/materials'

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="block">
      <span className="text-sm font-semibold text-strong">{label}</span>
      {hint && <span className="mt-0.5 block text-xs text-secondary">{hint}</span>}
      <span className="mt-1.5 block">{children}</span>
    </label>
  )
}

function useSubmit(action: () => Promise<void>) {
  const [busy, setBusy] = useState(false)
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    try { await action() } finally { setBusy(false) }
  }
  return { busy, submit }
}

export function MaterialLevelForm({ initial, onSubmit }: { initial: MaterialLevelInput; onSubmit: (input: MaterialLevelInput) => Promise<void> }) {
  const [form, setForm] = useState(initial)
  const { busy, submit } = useSubmit(() => onSubmit(form))
  return (
    <form className="space-y-5" onSubmit={submit}>
      <Field label="Level number" hint="Decides the order on the students' page">
        <input className="input" type="number" min={1} max={999} required value={form.number || ''} onChange={(e) => setForm({ ...form, number: Number(e.target.value) })} />
      </Field>
      <Field label="Title">
        <input className="input" required maxLength={200} value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
      </Field>
      <Field label="Prerequisites (optional)">
        <input className="input" maxLength={1000} value={form.prerequisites} onChange={(e) => setForm({ ...form, prerequisites: e.target.value })} />
      </Field>
      <Field label="Syllabus (optional)" hint="One topic per line">
        <textarea className="input min-h-40 py-2" maxLength={10000} value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
      </Field>
      <label className="flex items-center gap-3">
        <input type="checkbox" className="h-5 w-5 accent-primary" checked={form.published} onChange={(e) => setForm({ ...form, published: e.target.checked })} />
        <span className="text-sm font-semibold text-strong">Show to students</span>
      </label>
      <Button type="submit" disabled={busy}>{busy ? <BusyLabel>Saving</BusyLabel> : 'Save level'}</Button>
    </form>
  )
}

export function MaterialForm({ initial, onSubmit }: { initial: MaterialInput; onSubmit: (input: MaterialInput) => Promise<void> }) {
  const [form, setForm] = useState(initial)
  const { busy, submit } = useSubmit(() => onSubmit(form))
  return (
    <form className="space-y-5" onSubmit={submit}>
      <Field label="Title">
        <input className="input" required maxLength={200} value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
      </Field>
      <Field label="Link" hint="Starts with https://">
        <input className="input" type="url" required maxLength={2048} value={form.url} onChange={(e) => setForm({ ...form, url: e.target.value })} />
      </Field>
      <Field label="Section" hint="Only official materials count towards progress">
        <select className="input" value={form.section} onChange={(e) => setForm({ ...form, section: e.target.value as MaterialSection })}>
          {sections.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
        </select>
      </Field>
      <Field label="Type">
        <select className="input" value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value as MaterialKind })}>
          {Object.entries(kinds).map(([id, label]) => <option key={id} value={id}>{label}</option>)}
        </select>
      </Field>
      <Button type="submit" disabled={busy}>{busy ? <BusyLabel>Saving</BusyLabel> : 'Save material'}</Button>
    </form>
  )
}
