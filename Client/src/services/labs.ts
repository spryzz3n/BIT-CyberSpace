import { apiRequest } from './api'
import type { LabOutput, LabRecord } from '../types/labs'

const base = '/api/v1/admin/labs'

export const labsApi = {
  list: async (search: string) =>
    (await apiRequest<{ labs: LabRecord[] }>(search ? `${base}?search=${encodeURIComponent(search)}` : base)).labs,
  output: (id: number) => apiRequest<LabOutput>(`${base}/${id}/output`),
}
