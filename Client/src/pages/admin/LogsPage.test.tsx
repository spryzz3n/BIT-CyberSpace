import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { apiCalls, mockApi } from '../../test/api'
import { renderApp, setSession } from '../../test/renderApp'

const attempt = (id: number, patch: Record<string, unknown> = {}) => ({
  id, studentId: 'a', student: 'Asha', email: 'asha@example.edu', registerNumber: '7376', level: 'Level 1',
  status: 'evaluated', result: 'passed', score: 100, maxScore: 100, startedAt: '2026-12-28T06:00:00Z', endedAt: '2026-12-28T06:30:00Z',
  submissions: 3, correct: 2, labs: 2, savedLogs: 1, ...patch,
})
const lab = (id: number, patch: Record<string, unknown> = {}) => ({
  id, attemptId: 5, status: 'stopped', student: 'Asha', email: '', registerNumber: '7376', level: 'Level 1', questionCode: `nmap-0${id}`,
  image: `scenario${id}`, ip: '', createdAt: '2026-12-28T06:00:01Z', stoppedAt: '2026-12-28T06:30:00Z', hasOutput: true, logSaved: true, ...patch,
})
const base = '/api/v1/admin/logs'

describe('log analysis', () => {
  beforeEach(() => setSession('admin'))

  it('groups attempts by student and opens one', async () => {
    mockApi('GET', base, { attempts: [attempt(5), attempt(4, { studentId: 'r', student: 'Ravi' }), attempt(3, { result: 'failed' })] })
    mockApi('GET', `${base}/5`, { ...attempt(5), activity: [], labRecords: [] })
    renderApp('/admin/logs')
    const asha = within(await screen.findByRole('region', { name: 'Asha' }))
    expect(asha.getAllByRole('link')).toHaveLength(2)
    expect(within(screen.getByRole('region', { name: 'Ravi' })).getAllByRole('link')).toHaveLength(1)
    expect(asha.getByText('Not passed')).toBeInTheDocument()
    await userEvent.click(asha.getByRole('link', { name: /attempt #5/ }))
    expect(await screen.findByRole('heading', { name: 'Asha · attempt #5' })).toBeInTheDocument()
    expect(screen.getByText('Nothing was recorded for this attempt.')).toBeInTheDocument()
  })

  it('shows the activity and keeps each lab log separate', async () => {
    mockApi('GET', `${base}/5`, { ...attempt(5), labRecords: [lab(1), lab(2), lab(3, { hasOutput: false, logSaved: false })], activity: [
      { at: '2026-12-28T06:00:00Z', type: 'started', by: 'Dr Staff', correct: false, points: 0 },
      { at: '2026-12-28T06:10:00Z', type: 'answer', question: 'nmap-01', detail: 'Submit the flag', correct: false, points: 0 },
      { at: '2026-12-28T06:12:00Z', type: 'answer', question: 'nmap-01', detail: 'Submit the flag', correct: true, points: 50 },
    ] })
    const output = (text: string) => ({ text, truncated: false, live: false, exitCode: null })
    mockApi('GET', '/api/v1/admin/labs/1/output', output('from lab one'))
    mockApi('GET', '/api/v1/admin/labs/2/output', output('from lab two'))
    renderApp('/admin/logs/5')

    expect(await screen.findByText('from lab one')).toBeInTheDocument()
    const activity = within(screen.getByRole('region', { name: 'Activity' }))
    expect(activity.getByText('by Dr Staff')).toBeInTheDocument()
    expect(activity.getByText('Wrong answer')).toBeInTheDocument()
    expect(activity.getByText('Submit the flag (+50)')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: /nmap-02/ }))
    expect(await screen.findByText('from lab two')).toBeInTheDocument()
    expect(screen.queryByText('from lab one')).not.toBeInTheDocument()
    const download = screen.getByRole('link', { name: 'Download log' })
    expect(download).toHaveAttribute('href', expect.stringMatching(/\/api\/v1\/admin\/labs\/2\/log$/))
    expect(download).toHaveAttribute('download', '7376-attempt-5-nmap-02-2.log')

    await userEvent.click(screen.getByRole('button', { name: /nmap-03/ }))
    expect(screen.getByText('No saved log')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Download log' })).not.toBeInTheDocument()
  })

  it('is closed to students', async () => {
    setSession('student')
    renderApp('/admin/logs')
    expect(await screen.findByRole('heading', { name: 'Access denied' })).toBeInTheDocument()
    expect(apiCalls('GET', base)).toHaveLength(0)
  })
})
