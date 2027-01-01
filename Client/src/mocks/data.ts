import type { User } from '../types/domain'

export const demoUsers: Record<'student' | 'admin', User> = {
  student: { id: 'usr-stu-01', name: 'Maya Iyer', email: 'maya.iyer@demo.cyberspace.edu', role: 'student', initials: 'MI' },
  admin: { id: 'usr-adm-01', name: 'Dr. Arjun Sen', email: 'arjun.sen@demo.cyberspace.edu', role: 'admin', initials: 'AS' },
}
