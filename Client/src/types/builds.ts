// Types of the lab image build API (Server/internal/builds).

export type BuildStatus = 'queued' | 'running' | 'succeeded' | 'failed'

export interface LabBuild {
  id: number
  name: string
  // The image this build produces, for example cyberspace/web-login:12.
  image: string
  status: BuildStatus
  error?: string
  createdBy: string
  createdAt: string
  startedAt: string | null
  finishedAt: string | null
  // True when a question uses the image, so it cannot be deleted.
  inUse: boolean
  // Sent only when one build is read.
  log?: string
}

export interface LabBuildList {
  // False when the API runs without Docker.
  available: boolean
  // Queued builds wait until no test is in progress.
  waitingForTest: boolean
  builds: LabBuild[]
}
