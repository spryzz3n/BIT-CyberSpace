import type { AttemptResult, AttemptStatus } from './assessment'
import type { LabRecord } from './labs'

export interface AttemptRecord {
  id: number
  studentId: string
  student: string
  email: string
  registerNumber: string
  level: string
  status: AttemptStatus
  result: AttemptResult
  score: number
  maxScore: number
  startedAt: string | null
  endedAt: string | null
  // Answers sent, and how many of them were right.
  submissions: number
  correct: number
  labs: number
  savedLogs: number
}

export interface Activity {
  at: string
  type: string
  by?: string
  question?: string
  detail?: string
  correct: boolean
  points: number
}

export interface AttemptLog extends AttemptRecord {
  activity: Activity[]
  labRecords: LabRecord[]
}
