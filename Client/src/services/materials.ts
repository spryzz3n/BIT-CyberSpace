import { apiRequest } from './api'
import type { MaterialInput, MaterialLevel, MaterialLevelInput } from '../types/materials'

const admin = '/api/v1/admin/learning'
type Library = { levels: MaterialLevel[] }

// Every administrator's change answers with the whole library as it now
// stands.
const change = (method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown) =>
  apiRequest<Library>(`${admin}${path}`, { method, body }).then((r) => r.levels)

export const materialsApi = {
  library: () => apiRequest<Library>('/api/v1/learning').then((r) => r.levels),
  setCompleted: (materialId: number, completed: boolean) =>
    apiRequest<void>(`/api/v1/learning/materials/${materialId}`, { method: 'PUT', body: { completed } }),
  all: () => change('GET', ''),
  createLevel: (input: MaterialLevelInput) => change('POST', '/levels', input),
  updateLevel: (levelId: number, input: MaterialLevelInput) => change('PUT', `/levels/${levelId}`, input),
  removeLevel: (levelId: number) => change('DELETE', `/levels/${levelId}`),
  createMaterial: (levelId: number, input: MaterialInput) => change('POST', `/levels/${levelId}/materials`, input),
  updateMaterial: (materialId: number, input: MaterialInput) => change('PUT', `/materials/${materialId}`, input),
  removeMaterial: (materialId: number) => change('DELETE', `/materials/${materialId}`),
}
