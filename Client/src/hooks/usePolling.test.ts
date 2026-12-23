import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../services/api'
import { usePolling } from './usePolling'

const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))

describe('usePolling', () => {
  beforeEach(() => { vi.useFakeTimers() })
  afterEach(() => { vi.useRealTimers() })

  it('loads now, then on every interval', async () => {
    const load = vi.fn().mockResolvedValueOnce('first').mockResolvedValue('second')
    const { result } = renderHook(() => usePolling(load, 5000))
    expect(result.current.loading).toBe(true)

    await advance(0)
    expect(result.current).toMatchObject({ data: 'first', loading: false, error: '' })
    await advance(4999)
    expect(load).toHaveBeenCalledTimes(1)
    await advance(1)
    expect(result.current.data).toBe('second')
  })

  it('keeps the last good data when a refresh fails, and recovers', async () => {
    const load = vi.fn()
      .mockResolvedValueOnce('good')
      .mockRejectedValueOnce(new ApiError(403, 'lab_only', 'Only from the lab.'))
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockResolvedValue('new')
    const { result } = renderHook(() => usePolling(load, 5000))

    await advance(0)
    await advance(5000)
    expect(result.current).toMatchObject({ data: 'good', error: 'Only from the lab.' })
    await advance(5000)
    expect(result.current).toMatchObject({ data: 'good', error: 'Could not load the latest data.' })
    await advance(5000)
    expect(result.current).toMatchObject({ data: 'new', error: '' })
  })

  it('stops when the page closes', async () => {
    const load = vi.fn().mockResolvedValue('x')
    const { unmount } = renderHook(() => usePolling(load, 5000))
    await advance(0)
    unmount()
    await advance(20000)
    expect(load).toHaveBeenCalledTimes(1)
  })
})
