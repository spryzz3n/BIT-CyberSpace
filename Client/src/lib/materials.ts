import type { MaterialKind, MaterialLevel, MaterialSection } from '../types/materials'

export const sections: { id: MaterialSection; label: string; hint: string }[] = [
  { id: 'official', label: 'Official materials', hint: 'What the test is based on. These count towards your progress.' },
  { id: 'tips', label: 'Pass faster', hint: 'Short guides and cheat sheets for the test.' },
  { id: 'extra', label: 'Good to know', hint: 'Optional background and practice.' },
]

export const kinds: Record<MaterialKind, string> = { video: 'Video', document: 'Document', practice: 'Practice' }

// progressOf counts the official materials only; the rest are optional. A
// level without official materials counts everything it has.
export function progressOf(level: MaterialLevel) {
  const official = level.materials.filter((m) => m.section === 'official')
  const counted = official.length ? official : level.materials
  const done = counted.filter((m) => m.completed).length
  return { done, total: counted.length, percent: counted.length ? Math.floor((done / counted.length) * 100) : 0 }
}
