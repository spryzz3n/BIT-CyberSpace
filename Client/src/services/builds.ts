import { apiRequest } from './api'
import type { LabBuild, LabBuildList } from '../types/builds'

const base = '/api/v1/admin/lab-builds'

export const buildsApi = {
  list: () => apiRequest<LabBuildList>(base),
  get: (id: number) => apiRequest<LabBuild>(`${base}/${id}`),
  create: (name: string, file: File) => {
    const form = new FormData()
    form.append('file', file)
    return apiRequest<LabBuild>(`${base}?name=${encodeURIComponent(name)}`, { method: 'POST', body: form })
  },
  retry: (id: number) => apiRequest<LabBuild>(`${base}/${id}/retry`, { method: 'POST' }),
  remove: (id: number) => apiRequest<void>(`${base}/${id}`, { method: 'DELETE' }),
}
