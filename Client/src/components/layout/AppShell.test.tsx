import { fireEvent, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { renderApp, setSession } from '../../test/renderApp'
import { setPicture } from '../../test/session'

const picture = 'https://lh3.googleusercontent.com/a/x=s96-c'

describe('account menu', () => {
  it('shows the Google picture, and initials when it cannot load', async () => {
    setSession('student')
    setPicture(picture)
    renderApp('/student/learning')
    const account = await screen.findByRole('button', { name: 'Account menu of Maya Iyer' })
    const image = account.querySelector('img')!
    expect(image).toHaveAttribute('src', picture)
    expect(image).toHaveAttribute('referrerpolicy', 'no-referrer')

    fireEvent.error(image)
    expect(account.querySelector('img')).toBeNull()
    expect(account).toHaveTextContent('MI')
  })

  it('signs out', async () => {
    setSession('student')
    renderApp('/student/learning')
    await userEvent.click(await screen.findByRole('button', { name: /Account menu/ }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Sign out' }))
    expect(await screen.findByRole('heading', { name: 'Welcome back' })).toBeInTheDocument()
  })
})
