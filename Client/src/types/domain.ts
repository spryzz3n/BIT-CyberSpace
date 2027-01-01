export type Role = 'student' | 'admin'

export interface User {
  id: string
  name: string
  email: string
  role: Role
  initials: string
  // Google profile picture; absent when the account has none.
  picture?: string
}
