import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { attemptOutcome, formatBytes, formatCountdown, labSummary, passMarkLabel, remainingMs, serverOffset } from './assessment'
import type { LabStatus } from '../types/assessment'

const now = Date.parse('2026-12-23T10:00:00Z')
const minutes = (n: number) => n * 60_000
const iso = (ms: number) => new Date(ms).toISOString()

describe('countdown', () => {
  beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(now) })
  afterEach(() => { vi.useRealTimers() })

  it.each([
    ['right', 0],
    ['ten minutes slow', minutes(10)],
    ['ten minutes fast', -minutes(10)],
  ])('shows the server\'s time left when the student\'s clock is %s', (_, serverAhead) => {
    const serverNow = now + serverAhead
    const offset = serverOffset(iso(serverNow))
    expect(remainingMs(iso(serverNow + minutes(30)), offset, Date.now())).toBe(minutes(30))
  })

  it('stops at zero after the deadline and without one', () => {
    expect(remainingMs(iso(now - 1), 0, now)).toBe(0)
    expect(remainingMs(null, 0, now)).toBe(0)
  })

  it('formats hours, minutes and seconds, rounding down', () => {
    expect(formatCountdown(0)).toBe('00:00:00')
    expect(formatCountdown(59_999)).toBe('00:00:59')
    expect(formatCountdown(minutes(61) + 5000)).toBe('01:01:05')
    expect(formatCountdown(minutes(600))).toBe('10:00:00')
  })
})

describe('labels', () => {
  const lab = (status: LabStatus) => ({ hasLab: true, lab: { status } })
  const noLab = { hasLab: false, lab: null }

  it('sums up the labs of an attempt', () => {
    expect(labSummary([noLab])).toBeNull()
    expect(labSummary([noLab, lab('running')])).toEqual({ label: 'Running', tone: 'success' })
    expect(labSummary([lab('running'), lab('queued')])).toEqual({ label: '1 / 2 running', tone: 'info' })
    expect(labSummary([lab('running'), lab('failed')])).toEqual({ label: '1 / 2 running', tone: 'danger' })
    expect(labSummary([lab('running'), lab('running')])).toEqual({ label: '2 / 2 running', tone: 'success' })
  })

  it('never shows a revoked attempt as passed', () => {
    expect(attemptOutcome({ status: 'revoked', result: 'passed' }).label).toBe('Revoked')
    expect(attemptOutcome({ status: 'evaluated', result: 'passed' }).label).toBe('Passed')
    expect(attemptOutcome({ status: 'evaluated', result: 'failed' }).label).toBe('Not passed')
  })

  it('describes fixed and percentage pass marks', () => {
    expect(passMarkLabel({ passScore: 80, totalPoints: 100, passPercent: null })).toBe('80 / 100')
    expect(passMarkLabel({ passScore: 0, totalPoints: 40, passPercent: 60 })).toBe('60% of the marks dealt')
  })

  it('formats file sizes', () => {
    expect(formatBytes(1023)).toBe('1023 B')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(5 * 1024 * 1024)).toBe('5.0 MB')
  })
})
