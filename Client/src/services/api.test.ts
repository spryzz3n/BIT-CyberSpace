import { describe, expect, it, vi } from 'vitest'
import { mockApi, reply } from '../test/api'
import { ApiError, apiRequest, errorMessage } from './api'

const failure = (path: string) => apiRequest(path).then(() => { throw new Error('expected a failure') }, (err: unknown) => err)

describe('apiRequest', () => {
  it('sends the session cookie and a JSON body', async () => {
    mockApi('POST', '/api/v1/things', (body: unknown) => ({ got: body }))
    await expect(apiRequest('/api/v1/things', { method: 'POST', body: { a: 1 } })).resolves.toEqual({ got: { a: 1 } })
    expect(vi.mocked(fetch).mock.lastCall?.[1]).toMatchObject({
      credentials: 'include', headers: { 'Content-Type': 'application/json' },
    })
  })

  it('leaves the content type of an upload to the browser', async () => {
    mockApi('POST', '/api/v1/files', { ok: true })
    const form = new FormData()
    await apiRequest('/api/v1/files', { method: 'POST', body: form })
    const init = vi.mocked(fetch).mock.lastCall?.[1]
    expect(init?.body).toBe(form)
    expect(init?.headers).toBeUndefined()
  })

  it.each([202, 204])('accepts an empty %i response', async (status) => {
    mockApi('GET', '/api/v1/empty', reply(status))
    await expect(apiRequest('/api/v1/empty')).resolves.toBeUndefined()
  })

  it('reports the server\'s code and message', async () => {
    mockApi('GET', '/api/v1/closed', reply(409, { code: 'attempt_closed', message: 'The attempt is over.' }))
    const err = await failure('/api/v1/closed')
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 409, code: 'attempt_closed', message: 'The attempt is over.' })
    expect(errorMessage(err)).toBe('The attempt is over.')
  })

  it('handles an error page that is not JSON', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(new Response('<h1>502 Bad Gateway</h1>', { status: 502 }))
    expect(await failure('/api/v1/down')).toMatchObject({
      status: 502, code: 'request_failed', message: 'The request could not be completed.',
    })
  })
})

describe('errorMessage', () => {
  it('hides technical errors behind the fallback', () => {
    expect(errorMessage(new TypeError('Failed to fetch'), 'Could not save.')).toBe('Could not save.')
  })
})
