import { apiBase, apiRequest } from './api'
import type { AttemptLog, AttemptRecord } from '../types/logs'

const base = '/api/v1/admin/logs'

export const logsApi = {
  attempts: (search: string) =>
    apiRequest<{ attempts: AttemptRecord[] }>(search ? `${base}?search=${encodeURIComponent(search)}` : base).then((r) => r.attempts),
  attempt: (id: number) => apiRequest<AttemptLog>(`${base}/${id}`),
  // A plain link: the browser downloads the file with the session cookie.
  downloadUrl: (labId: number) => `${apiBase}/api/v1/admin/labs/${labId}/log`,
}
