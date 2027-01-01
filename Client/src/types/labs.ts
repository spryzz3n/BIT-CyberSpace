import type { LabStatus } from './assessment'

export interface LabRecord {
  id: number
  attemptId: number
  status: LabStatus
  student: string
  email: string
  registerNumber: string
  level: string
  questionCode: string
  image: string
  ip: string
  createdAt: string
  stoppedAt: string | null
  error?: string
  hasOutput: boolean
  /** The lab ended and its log can be downloaded. */
  logSaved: boolean
}

export interface LabOutput {
  text: string
  /** Only the end of a long output is sent. */
  truncated: boolean
  /** Read from the running container rather than the saved log. */
  live: boolean
  /** Set when the lab's program ended although the lab was not stopped. */
  exitCode: number | null
}
