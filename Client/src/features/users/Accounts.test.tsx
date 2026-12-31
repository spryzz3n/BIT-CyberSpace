import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { demoUsers } from '../../mocks/data'
import { apiCalls, mockApi, reply } from '../../test/api'
import { renderApp, setSession } from '../../test/renderApp'

const admin = (id: number, name: string, email: string) => ({
  id, publicId: `01ADMIN${id}`, name, email, status: 'active', lastLoginAt: null, createdAt: '2026-10-22T08:00:00Z',
})

describe('accounts', () => {
  beforeEach(() => setSession('admin'))

  it('imports a student list and shows the rows it skipped', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/students?search=', { students: [] })
    mockApi('POST', '/api/v1/admin/students/import', {
      created: 7438, updated: 0, unchanged: 0,
      skipped: [{ sheet: 'I Name List', row: 1392, registerNumber: '7376252IT315', email: 'rupeshj.it25@bitsathy.ac.in',
        reason: 'Conflicts with I Name List row 1403 (same email or register number, different details)' }],
    })
    renderApp('/admin/students')

    expect(await screen.findByText('No students found')).toBeInTheDocument()
    const file = new File(['xlsx'], 'students.xlsx', { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' })
    await user.upload(screen.getByLabelText('Student list workbook'), file)

    const result = await screen.findByRole('status', { name: 'Import result' })
    expect(within(result).getByText('7438')).toBeInTheDocument()
    expect(within(result).getByText(/Conflicts with I Name List row 1403/)).toBeInTheDocument()
    expect(apiCalls('POST', '/api/v1/admin/students/import')).toHaveLength(1)
    // The list reloads after the import (the search is debounced).
    await waitFor(() => expect(apiCalls('GET', '/api/v1/admin/students?search=').length).toBeGreaterThan(1))
  })

  it('adds an administrator and reports a refusal', async () => {
    const user = userEvent.setup()
    let admins = [admin(1, 'Dr Staff', 'staff@bitsathy.ac.in')]
    mockApi('GET', '/api/v1/admin/admins', () => ({ admins }))
    mockApi('POST', '/api/v1/admin/admins', (body: unknown) => {
      const input = body as { name: string; email: string }
      if (input.email === 'taken@bitsathy.ac.in') return reply(409, { code: 'conflict', message: 'an account with this email already exists' })
      admins = [...admins, admin(2, input.name, input.email)]
      return admins[1]
    })
    renderApp('/admin/administrators')

    expect(await screen.findByText('Dr Staff')).toBeInTheDocument()
    await user.type(screen.getByLabelText('Name'), 'Prof New')
    await user.type(screen.getByLabelText(/Google Workspace email/), 'new@bitsathy.ac.in')
    await user.click(screen.getByRole('button', { name: /Add administrator/ }))

    expect(await screen.findByText('Prof New can now sign in as an administrator.')).toBeInTheDocument()
    expect(await screen.findByText('new@bitsathy.ac.in')).toBeInTheDocument()
    expect(apiCalls('POST', '/api/v1/admin/admins')[0].body).toEqual({ name: 'Prof New', email: 'new@bitsathy.ac.in' })
    expect(screen.getByLabelText('Name')).toHaveValue('')

    await user.type(screen.getByLabelText('Name'), 'Again')
    await user.type(screen.getByLabelText(/Google Workspace email/), 'taken@bitsathy.ac.in')
    await user.click(screen.getByRole('button', { name: /Add administrator/ }))
    expect(await screen.findByText('an account with this email already exists')).toBeInTheDocument()
  })

  it('suspends an administrator after confirming, and reactivates them', async () => {
    const user = userEvent.setup()
    let status = 'active'
    mockApi('GET', '/api/v1/admin/admins', () => ({
      admins: [{ ...admin(1, 'Dr Staff', 'staff@bitsathy.ac.in'), status }, { ...admin(2, 'Me', 'me@bitsathy.ac.in'), publicId: demoUsers.admin.id }],
    }))
    mockApi('PUT', '/api/v1/admin/accounts/01ADMIN1/status', (body: unknown) => {
      status = (body as { status: string }).status
      return reply(204)
    })
    renderApp('/admin/administrators')

    // Your own account has no button.
    expect(await screen.findAllByRole('button', { name: /^Suspend/ })).toHaveLength(1)
    await user.click(screen.getByRole('button', { name: 'Suspend Dr Staff' }))
    expect(apiCalls('PUT')).toHaveLength(0)
    const dialog = within(screen.getByRole('alertdialog'))
    await user.type(dialog.getByRole('textbox'), 'left')
    await user.click(dialog.getByRole('button', { name: 'Suspend' }))

    await user.click(await screen.findByRole('button', { name: 'Reactivate Dr Staff' }))
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Reactivate' }))
    expect(await screen.findByRole('button', { name: 'Suspend Dr Staff' })).toBeInTheDocument()
    expect(apiCalls('PUT').map((c) => c.body)).toEqual([{ status: 'suspended', reason: 'left' }, { status: 'active', reason: '' }])
  })

  it('explains why a student cannot be suspended', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/students?search=', {
      students: [{ id: '01STU', name: 'Ola', email: 'ola@bitsathy.ac.in', registerNumber: '', status: 'active', levelsPassed: 0, lastAttempt: null, cooldownUntil: null }],
    })
    mockApi('PUT', '/api/v1/admin/accounts/01STU/status', reply(409, { code: 'conflict', message: 'this student is taking a test' }))
    renderApp('/admin/students')
    await user.click(await screen.findByRole('button', { name: 'Suspend Ola' }))
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Suspend' }))
    expect(await screen.findByText('this student is taking a test')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Suspend Ola' })).toBeInTheDocument()
  })

  const pupil = (status: string) => ({
    id: '01STU', name: 'Ola', email: 'ola@bitsathy.ac.in', registerNumber: '', status, levelsPassed: 0, lastAttempt: null, cooldownUntil: null,
  })

  it('makes a student an administrator after warning what that allows', async () => {
    const user = userEvent.setup()
    let students = [pupil('active')]
    mockApi('GET', '/api/v1/admin/students?search=', () => ({ students }))
    mockApi('PUT', '/api/v1/admin/accounts/01STU/role', () => {
      students = []
      return reply(204)
    })
    renderApp('/admin/students')

    await user.click(await screen.findByRole('button', { name: 'Make administrator: Ola' }))
    const dialog = within(screen.getByRole('alertdialog', { name: 'Make Ola an administrator?' }))
    expect(dialog.getByText(/manage tests, levels and accounts.*build images on the server.*signed out everywhere/)).toBeInTheDocument()
    expect(apiCalls('PUT')).toHaveLength(0)
    await user.type(dialog.getByRole('textbox'), 'lab staff')
    await user.click(dialog.getByRole('button', { name: 'Make administrator' }))

    expect(await screen.findByText('Ola is now an administrator.')).toBeInTheDocument()
    expect(await screen.findByText('No students found')).toBeInTheDocument()
    expect(apiCalls('PUT')[0].body).toEqual({ role: 'admin', reason: 'lab staff' })
  })

  it('explains why a student cannot be made an administrator', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/students?search=', { students: [pupil('active')] })
    mockApi('PUT', '/api/v1/admin/accounts/01STU/role', reply(409, { code: 'conflict', message: 'this student is taking a test' }))
    renderApp('/admin/students')
    await user.click(await screen.findByRole('button', { name: 'Make administrator: Ola' }))
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Make administrator' }))
    expect(await screen.findByText('this student is taking a test')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Make administrator: Ola' })).toBeInTheDocument()
  })

  it('says a suspended student stays suspended, and leaves archived ones alone', async () => {
    const user = userEvent.setup()
    mockApi('GET', '/api/v1/admin/students?search=', { students: [pupil('suspended'), { ...pupil('archived'), id: '02STU', name: 'Old' }] })
    renderApp('/admin/students')
    await user.click(await screen.findByRole('button', { name: 'Make administrator: Ola' }))
    expect(within(screen.getByRole('alertdialog')).getByText(/The account stays suspended/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Make administrator: Old' })).not.toBeInTheDocument()
  })

  it('makes another administrator a student, but never yourself', async () => {
    const user = userEvent.setup()
    const me = { ...admin(2, 'Me', 'me@bitsathy.ac.in'), publicId: demoUsers.admin.id }
    let admins = [admin(1, 'Dr Staff', 'staff@bitsathy.ac.in'), me]
    mockApi('GET', '/api/v1/admin/admins', () => ({ admins }))
    mockApi('PUT', '/api/v1/admin/accounts/01ADMIN1/role', () => {
      admins = [me]
      return reply(204)
    })
    renderApp('/admin/administrators')

    expect(await screen.findAllByRole('button', { name: /^Make student/ })).toHaveLength(1)
    await user.click(screen.getByRole('button', { name: 'Make student: Dr Staff' }))
    const dialog = within(screen.getByRole('alertdialog', { name: 'Make Dr Staff a student?' }))
    expect(dialog.getByText(/lose access to every administrator page/)).toBeInTheDocument()
    await user.click(dialog.getByRole('button', { name: 'Make student' }))

    expect(await screen.findByText('Dr Staff is now a student.')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByText('staff@bitsathy.ac.in')).not.toBeInTheDocument())
    expect(apiCalls('PUT')[0].body).toEqual({ role: 'student', reason: '' })
  })
})
