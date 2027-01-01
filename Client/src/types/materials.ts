export type MaterialSection = 'official' | 'tips' | 'extra'
export type MaterialKind = 'video' | 'document' | 'practice'

export interface Material {
  id: number
  section: MaterialSection
  kind: MaterialKind
  title: string
  url: string
  // The signed-in student's own mark.
  completed: boolean
}

// A level of the learning library. It is not a test level: the two lists
// are managed separately.
export interface MaterialLevel {
  id: number
  number: number
  title: string
  prerequisites: string
  description: string
  published: boolean
  materials: Material[]
}

export type MaterialLevelInput = Omit<MaterialLevel, 'id' | 'materials'>
export type MaterialInput = Omit<Material, 'id' | 'completed'>
