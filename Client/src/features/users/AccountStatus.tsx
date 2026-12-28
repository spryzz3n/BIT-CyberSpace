import { useState } from 'react'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { StatusBadge } from '../../components/ui/StatusBadge'
import { useToast } from '../../components/ui/Toast'
import { errorMessage } from '../../services/api'
import { usersApi } from '../../services/users'
import { useAuth } from '../auth/AuthContext'

interface Props {
  publicId: string
  name: string
  status: string
  onChanged: () => void
}

// AccountStatus shows whether an account can sign in, with a button to
// suspend or reactivate it. Your own account and archived ones have none.
export function AccountStatus({ publicId, name, status, onChanged }: Props) {
  const [open, setOpen] = useState(false)
  const { user } = useAuth()
  const { notify } = useToast()
  const active = status === 'active'
  const action = active ? 'Suspend' : 'Reactivate'

  const change = async (reason = '') => {
    try {
      await usersApi.setStatus(publicId, active ? 'suspended' : 'active', reason)
      notify(active ? `${name} is suspended and signed out.` : `${name} can sign in again.`)
      onChanged()
    } catch (err) {
      notify(errorMessage(err, 'The account could not be changed.'), 'error')
    } finally {
      setOpen(false)
    }
  }

  return (
    <div className="flex items-center gap-2">
      <StatusBadge tone={active ? 'success' : status === 'suspended' ? 'danger' : 'neutral'}>{status}</StatusBadge>
      {publicId !== user?.id && (active || status === 'suspended') && (
        <Button variant="ghost" type="button" aria-label={`${action} ${name}`} onClick={() => setOpen(true)}>{action}</Button>
      )}
      <ConfirmDialog
        open={open}
        title={`${action} ${name}?`}
        description={active
          ? 'They are signed out everywhere and cannot sign in until reactivated. Their records are kept.'
          : 'They can sign in again with their Google account.'}
        confirmLabel={action}
        tone={active ? 'danger' : 'primary'}
        requireReason
        onCancel={() => setOpen(false)}
        onConfirm={change}
      />
    </div>
  )
}
