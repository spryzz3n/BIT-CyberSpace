// Types of the level builder API (Server/internal/levels). Expected answers
// are write-only: the server stores them as keyed digests and never sends
// them back.

export type LevelStatus = 'draft' | 'published'

export interface LevelAnswer {
  id: number
  prompt: string
  marks: number
}

export interface LevelFile {
  id: number
  name: string
  size: number
  present: boolean
}

// Every question is a scenario unless the level began as an imported one.
export type QuestionType = 'wireshark' | 'nmap' | 'scenario'

export interface LevelQuestion {
  id: number
  code: string
  prompt: string
  type: QuestionType
  image: string
  // The capture file an imported question came with, or empty.
  capture: string
  capturePresent: boolean
  // Only imported questions have one.
  difficulty: '' | 'easy' | 'hard'
  // Over every version of the level.
  timesDealt: number
  marks: number
  answers: LevelAnswer[]
  files: LevelFile[]
  rules: QuestionRules
}

export type RuleAudience = 'off' | 'all' | 'students'

export interface RuleStudent {
  id: string
  name: string
  email: string
  registerNumber: string
}

export interface QuestionRule {
  for: RuleAudience
  students: RuleStudent[]
}

// Exceptions to dealing a question at random. A student named in one rule is
// not affected by the other being set for everyone.
export interface QuestionRules {
  default: QuestionRule
  omit: QuestionRule
}

export interface QuestionRulesInput {
  default: { for: RuleAudience; studentIds: string[] }
  omit: { for: RuleAudience; studentIds: string[] }
}

export interface Level {
  id: number
  sequence: number
  name: string
  title: string
  instructions: string
  durationMinutes: number
  questionsPerAttempt: number
  passPercent: number
  status: LevelStatus
  // False for Level 1, which was imported and is read-only here.
  built: boolean
  questionCount: number
  // Attempts at every version of the level.
  attempts: number
  questions?: LevelQuestion[]
}

// The lab images on the server. available is false when the API runs without
// Docker, where names cannot be checked.
export interface LabImages {
  available: boolean
  images: string[]
}

export interface LevelInput {
  name: string
  title: string
  instructions: string
  durationMinutes: number
  questionsPerAttempt: number
  passPercent: number
}

export interface AnswerInput {
  // Set when editing an existing answer; answer may then be left empty to
  // keep the stored one.
  id?: number
  prompt: string
  answer: string
  marks: number
}

export interface QuestionInput {
  type: QuestionType
  prompt: string
  image: string
  answers: AnswerInput[]
}
