import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { apiCalls, mockApi, reply } from '../../test/api'
import { renderApp, setSession } from '../../test/renderApp'

const lab = (patch: Record<string, unknown> = {}) => ({
  id: 9, attemptId: 3, status: 'running', student: 'Asha', email: 'asha@example.edu', registerNumber: '7376', level: 'Level 1',
  questionCode: 'web-01', image: 'juice-shop:latest', ip: '192.168.20.130', createdAt: '2026-12-28T06:00:00Z', stoppedAt: null,
  hasOutput: true, ...patch,
})
const output = (patch = {}) => ({ text: 'listening\n', truncated: false, live: true, exitCode: null, ...patch })
const base = '/api/v1/admin/labs'

describe('labs page', () => {
  beforeEach(() => setSession('admin'))

  it('shows the output of running and finished labs', async () => {
    mockApi('GET', base, { labs: [
      lab(),
      lab({ id: 8, status: 'stopped', student: 'Ravi', stoppedAt: '2026-12-28T05:00:00Z' }),
      lab({ id: 7, status: 'failed', student: 'Mira', hasOutput: false, error: 'image not found' }),
    ] })
    mockApi('GET', `${base}/9/output`, output())
    mockApi('GET', `${base}/8/output`, output({ text: 'goodbye\n', live: false, truncated: true }))
    const user = userEvent.setup()
    renderApp('/admin/labs')

    const running = within(await screen.findByRole('region', { name: 'Running now' }))
    const finished = within(screen.getByRole('region', { name: 'Finished' }))
    expect(running.queryByText('Ravi')).not.toBeInTheDocument()
    expect(finished.getByText('image not found')).toBeInTheDocument()
    expect(finished.getByText('No saved output')).toBeInTheDocument()

    await user.click(running.getByRole('button', { name: /View output/ }))
    expect(await screen.findByText('listening')).toBeInTheDocument()
    expect(screen.getByText(/^Live/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Close drawer' }))

    await user.click(finished.getByRole('button', { name: /Ravi/ }))
    expect(await screen.findByText('goodbye')).toBeInTheDocument()
    expect(screen.getByText(/^Saved output/)).toBeInTheDocument()
    expect(screen.getByText(/Only the most recent output/)).toBeInTheDocument()
  })

  it('warns when a running lab has stopped working, and explains errors', async () => {
    mockApi('GET', base, { labs: [lab(), lab({ id: 10, student: 'Ravi' })] })
    mockApi('GET', `${base}/9/output`, output({ text: '', exitCode: 1 }))
    mockApi('GET', `${base}/10/output`, reply(500, { code: 'internal_error', message: 'The lab could not be read.' }))
    const user = userEvent.setup()
    renderApp('/admin/labs')

    await user.click(await screen.findByRole('button', { name: /Asha/ }))
    expect(await screen.findByText(/exit code 1/)).toBeInTheDocument()
    expect(screen.getByText('This lab has not printed anything yet.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Close drawer' }))
    await user.click(screen.getByRole('button', { name: /Ravi/ }))
    expect(await screen.findByText('The lab could not be read.')).toBeInTheDocument()
  })

  it('searches on the server', async () => {
    mockApi('GET', base, { labs: [lab()] })
    mockApi('GET', `${base}?search=ravi%20k`, { labs: [] })
    const user = userEvent.setup()
    renderApp('/admin/labs')
    await screen.findByText('Asha')
    await user.type(screen.getByRole('searchbox'), 'ravi k')
    expect(await screen.findByText('No running lab matches this search.')).toBeInTheDocument()
    await waitFor(() => expect(apiCalls('GET', `${base}?search=ravi%20k`)).not.toHaveLength(0))
  })

  it('is closed to students', async () => {
    setSession('student')
    renderApp('/admin/labs')
    expect(await screen.findByRole('heading', { name: /access|permission|authori/i })).toBeInTheDocument()
    expect(apiCalls('GET', base)).toHaveLength(0)
  })
})
