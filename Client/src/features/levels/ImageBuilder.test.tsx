import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { apiCalls, mockApi, reply } from '../../test/api'
import { renderApp, setSession } from '../../test/renderApp'

const level = {
  id: 2, sequence: 2, name: 'Level 2', title: 'Web', instructions: '', durationMinutes: 60, questionsPerAttempt: 1,
  passPercent: 60, status: 'draft', built: true, questionCount: 0, attempts: 0, questions: [],
}
const build = (patch: Record<string, unknown> = {}) => ({
  id: 7, name: 'web-login', image: 'cyberspace/web-login:7', status: 'queued', createdBy: 'Ola', createdAt: '2026-12-26T04:00:00Z',
  startedAt: null, finishedAt: null, inUse: false, ...patch,
})
const list = (builds: unknown[], patch = {}) => ({ available: true, waitingForTest: false, builds, ...patch })
const base = '/api/v1/admin/lab-builds'

async function openBuilder() {
  const user = userEvent.setup()
  renderApp('/admin/levels/2')
  await user.click(await screen.findByRole('button', { name: /Add question/ }))
  const form = screen.getByRole('dialog')
  await user.click(within(form).getByLabelText('Build a new image'))
  return { user, form: within(form) }
}

describe('building a lab image', () => {
  beforeEach(() => {
    setSession('admin')
    mockApi('GET', '/api/v1/admin/levels/2', level)
  })

  it('uploads an archive and uses the finished image in the question', async () => {
    let builds: unknown[] = []
    mockApi('GET', base, () => list(builds))
    mockApi('POST', `${base}?name=web-login`, () => { builds = [build({ status: 'succeeded' })]; return reply(201, build()) })
    mockApi('GET', '/api/v1/admin/lab-images', { available: true, images: ['cyberspace/web-login:7'] })
    const { user, form } = await openBuilder()

    // A question cannot be saved until a finished image is chosen.
    expect(form.getByRole('button', { name: 'Save question' })).toBeDisabled()
    expect(form.getByRole('button', { name: /Upload and build/ })).toBeDisabled()
    await user.type(form.getByLabelText('Image name'), 'web-login')
    await user.upload(form.getByLabelText(/Lab files/), new File(['zip'], 'lab.zip', { type: 'application/zip' }))
    await user.click(form.getByRole('button', { name: /Upload and build/ }))

    await user.click(await form.findByRole('button', { name: 'Use this image' }))
    expect(form.getByLabelText('Use an image on the server')).toBeChecked()
    expect(form.getByLabelText(/Docker image/)).toHaveValue('cyberspace/web-login:7')
    expect(form.getByRole('button', { name: 'Save question' })).toBeEnabled()
  })

  it('shows why an upload was refused and keeps what was entered', async () => {
    mockApi('GET', base, list([]))
    mockApi('POST', `${base}?name=web`, reply(400, { code: 'invalid_input', message: 'the archive has no Dockerfile' }))
    const { user, form } = await openBuilder()
    await user.type(form.getByLabelText('Image name'), 'web{Enter}')
    await user.upload(form.getByLabelText(/Lab files/), new File(['zip'], 'lab.zip', { type: 'application/zip' }))
    await user.click(form.getByRole('button', { name: /Upload and build/ }))
    expect(await form.findByRole('alert')).toHaveTextContent('the archive has no Dockerfile')
    expect(form.getByLabelText('Image name')).toHaveValue('web')
    expect(form.getByRole('button', { name: /Upload and build/ })).toBeEnabled()
  })

  it('shows a failed build with its log and retries it', async () => {
    mockApi('GET', base, list([build({ status: 'failed', error: 'returned a non-zero code: 1' })]))
    mockApi('GET', `${base}/7`, build({ status: 'failed', log: 'Step 1/2 : FROM ubuntu' }))
    mockApi('POST', `${base}/7/retry`, build())
    const { user, form } = await openBuilder()
    expect(await form.findByText('returned a non-zero code: 1')).toBeInTheDocument()
    expect(form.queryByRole('button', { name: 'Use this image' })).not.toBeInTheDocument()
    await user.click(form.getByRole('button', { name: 'Show log' }))
    expect(await form.findByText('Step 1/2 : FROM ubuntu')).toBeInTheDocument()
    await user.click(form.getByRole('button', { name: 'Retry' }))
    expect(apiCalls('POST', `${base}/7/retry`)).toHaveLength(1)
  })

  it('deletes only after confirming, and never an image in use', async () => {
    mockApi('GET', base, list([
      build({ status: 'succeeded' }),
      build({ id: 6, image: 'cyberspace/used:6', status: 'succeeded', inUse: true }),
    ]))
    mockApi('DELETE', `${base}/7`, reply(204))
    const { user, form } = await openBuilder()
    const used = within(await form.findByRole('listitem', { name: 'cyberspace/used:6' }))
    expect(used.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
    expect(used.getByText('Used by a question')).toBeInTheDocument()

    await user.click(form.getByRole('button', { name: 'Delete' }))
    expect(apiCalls('DELETE')).toHaveLength(0)
    await user.click(form.getByRole('button', { name: 'Delete for good' }))
    expect(apiCalls('DELETE', `${base}/7`)).toHaveLength(1)
  })

  it('says when builds wait for a test to finish', async () => {
    mockApi('GET', base, list([build()], { waitingForTest: true }))
    const { form } = await openBuilder()
    expect(await form.findByText('Waiting for the test to finish')).toBeInTheDocument()
  })

  it('offers no upload without Docker', async () => {
    mockApi('GET', base, list([], { available: false }))
    const { form } = await openBuilder()
    expect(await form.findByText(/Docker is not connected/)).toBeInTheDocument()
    expect(form.queryByLabelText('Image name')).not.toBeInTheDocument()
  })
})
