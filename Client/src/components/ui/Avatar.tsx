import { useState } from 'react'
import type { User } from '../../types/domain'

// Avatar shows the Google profile picture as Google serves it, so an animated
// one stays animated. Initials stand in when there is none or it cannot load,
// for example on a lab PC without internet access.
export function Avatar({ user }: { user: User }) {
  const [failed, setFailed] = useState<string>()
  if (user.picture && user.picture !== failed) {
    return <img src={user.picture} alt="" referrerPolicy="no-referrer" onError={() => setFailed(user.picture)} className="h-9 w-9 shrink-0 rounded-full object-cover" />
  }
  return <div className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-primary-light text-sm font-bold text-primary-dark">{user.initials}</div>
}
