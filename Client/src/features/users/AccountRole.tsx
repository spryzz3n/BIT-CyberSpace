import { useState } from 'react'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { useToast } from '../../components/ui/Toast'
import { errorMessage } from '../../services/api'
import { usersApi } from '../../services/users'
import type { AccountRole as Role } from '../../types/users'
import { useAuth } from '../auth/AuthContext'

interface Props {
  publicId: string
  name: string
  status: string
  role: Role
  onChanged: () => void
}

const promotion = 'They will be able to manage tests, levels and accounts, including other administrators, and build images on the server. '
  + 'They can no longer take tests, and attendance they have not used is withdrawn. Their profile and results are kept.'
const demotion = 'They lose access to every administrator page and can take tests like any student. What they created stays, and so do earlier results. '
  + 'If they have no register number, importing a student list with their email adds it.'

// AccountRole is the button that makes a student an administrator, or the
// reverse. Your own account and archived ones have none.
export function AccountRole({ publicId, name, status, role, onChanged }: Props) {
  const [open, setOpen] = useState(false)
  const { user } = useAuth()
  const { notify } = useToast()
  const promoting = role === 'student'
  const action = promoting ? 'Make administrator' : 'Make student'
  const target = promoting ? 'an administrator' : 'a student'

  if (publicId === user?.id || (status !== 'active' && status !== 'suspended')) return null

  const change = async (reason = '') => {
    try {
      await usersApi.setRole(publicId, promoting ? 'admin' : 'student', reason)
      notify(`${name} is now ${target}.`)
      onChanged()
    } catch (err) {
      notify(errorMessage(err, 'The role could not be changed.'), 'error')
    } finally {
      setOpen(false)
    }
  }

  return (
    <>
      <Button variant="ghost" type="button" aria-label={`${action}: ${name}`} onClick={() => setOpen(true)}>{action}</Button>
      <ConfirmDialog
        open={open}
        title={`Make ${name} ${target}?`}
        description={`${promoting ? promotion : demotion} ${status === 'active'
          ? 'They are signed out everywhere, and the change applies when they sign in again.'
          : 'The account stays suspended.'}`}
        confirmLabel={action}
        tone="danger"
        requireReason
        onCancel={() => setOpen(false)}
        onConfirm={change}
      />
    </>
  )
}
