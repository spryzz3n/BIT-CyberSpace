import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { apiCalls, mockApi, reply } from '../../test/api'
import { renderApp, setSession } from '../../test/renderApp'

const off = { for: 'off', students: [] }
const asha = { id: 'st-1', name: 'Asha', email: 'asha@example.edu', registerNumber: '7376' }
const level = (rules: unknown = { default: off, omit: off }) => ({
  id: 2, sequence: 2, name: 'Level 2', title: 'Web', instructions: '', durationMinutes: 60, questionsPerAttempt: 1, passPercent: 60,
  status: 'published', built: true, questionCount: 1, attempts: 0,
  questions: [{ id: 5, code: 'q-01', prompt: 'Scenario', type: 'scenario', capture: '', capturePresent: false, difficulty: '', timesDealt: 0, image: '', marks: 10, answers: [{ id: 50, prompt: 'Flag', marks: 10 }], files: [], rules }],
})
const base = '/api/v1/admin/levels/2'

async function openRules() {
  const user = userEvent.setup()
  renderApp('/admin/levels/2')
  await user.click(await screen.findByRole('button', { name: 'Default or omit q-01' }))
  const form = within(screen.getByRole('dialog'))
  return { user, form, always: within(form.getByRole('group', { name: 'Default question' })), omit: within(form.getByRole('group', { name: 'Omit question' })) }
}

describe('default and omitted questions', () => {
  beforeEach(() => setSession('admin'))

  it('is off at first and can be set for specific students on a published level', async () => {
    const rules = { default: { for: 'students', students: [asha] }, omit: { for: 'all', students: [] } }
    mockApi('GET', base, level())
    mockApi('GET', '/api/v1/admin/students?search=ash', { students: [asha] })
    mockApi('PUT', `${base}/questions/5/rules`, level(rules))
    const { user, form, always, omit } = await openRules()

    expect(always.getByLabelText('Off')).toBeChecked()
    expect(omit.getByLabelText('Off')).toBeChecked()
    await user.click(omit.getByLabelText('All students'))
    await user.click(always.getByLabelText('Specific students'))
    expect(form.getByRole('button', { name: 'Save options' })).toBeDisabled()
    await user.type(always.getByRole('searchbox'), 'ash')
    await user.click(await always.findByRole('button', { name: /Asha/ }))
    await user.click(form.getByRole('button', { name: 'Save options' }))

    expect(await screen.findByText('Default: 1 student(s)')).toBeInTheDocument()
    expect(screen.getByText('Omitted: all students')).toBeInTheDocument()
    expect(apiCalls('PUT', `${base}/questions/5/rules`)[0].body).toEqual({
      default: { for: 'students', studentIds: ['st-1'] }, omit: { for: 'all', studentIds: [] },
    })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('refuses contradictions and shows why the server refused', async () => {
    mockApi('GET', base, level({ default: { for: 'students', students: [asha] }, omit: { for: 'students', students: [asha] } }))
    mockApi('PUT', `${base}/questions/5/rules`, reply(400, { code: 'invalid_input', message: 'only 0 question(s) would be left for all students, but each student gets 1' }))
    const { user, form, always, omit } = await openRules()

    expect(form.getByText('Asha: choose either default or omit.')).toBeInTheDocument()
    await user.click(always.getByLabelText('All students'))
    await user.click(omit.getByLabelText('All students'))
    expect(form.getByText(/cannot be both default and omitted/)).toBeInTheDocument()
    expect(form.getByRole('button', { name: 'Save options' })).toBeDisabled()

    await user.click(always.getByLabelText('Off'))
    await user.click(form.getByRole('button', { name: 'Save options' }))
    expect(await screen.findByText(/only 0 question\(s\) would be left/)).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })
})
