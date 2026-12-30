import { apiRequest } from './api'
import type { AccountRole, AccountStatus, AdminAccount, AdminInput, ImportResult } from '../types/users'

// Accounts are created only here: sign-in never registers anyone.
export const usersApi = {
  importStudents: (file: File) => {
    const form = new FormData()
    form.append('file', file)
    return apiRequest<ImportResult>('/api/v1/admin/students/import', { method: 'POST', body: form })
  },
  admins: () => apiRequest<{ admins: AdminAccount[] }>('/api/v1/admin/admins').then((r) => r.admins),
  createAdmin: (input: AdminInput) => apiRequest<AdminAccount>('/api/v1/admin/admins', { method: 'POST', body: input }),
  // Works for students and administrators alike.
  setStatus: (publicId: string, status: AccountStatus, reason: string) =>
    apiRequest<void>(`/api/v1/admin/accounts/${encodeURIComponent(publicId)}/status`, { method: 'PUT', body: { status, reason } }),
  setRole: (publicId: string, role: AccountRole, reason: string) =>
    apiRequest<void>(`/api/v1/admin/accounts/${encodeURIComponent(publicId)}/role`, { method: 'PUT', body: { role, reason } }),
}
