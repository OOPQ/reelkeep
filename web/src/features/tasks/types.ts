export type TaskState = 'queued' | 'running' | 'paused' | 'succeeded' | 'failed' | 'cancelled'

export type TaskAction = {
  id: string
  label: string
  method: string
  endpoint: string
  body?: Record<string, unknown>
  danger?: boolean
}

export type TaskProgress = {
  done: number
  total: number
  percent: number
  indeterminate: boolean
  bytes?: number
  totalBytes?: number
  speed?: number
}

export type Task = {
  id: string
  kind: string
  title: string
  subtitle?: string
  phase?: string
  state: TaskState
  progress: TaskProgress
  error?: string
  startedAt?: string
  finishedAt?: string
  elapsedSeconds?: number
  actions?: TaskAction[]
  href?: string
  meta?: {
    token?: string
    state?: string
    speed?: number
    preset?: string
    currentToken?: string
    coversFailed?: number
    chartId?: string
    source?: string
    rank?: string
    tools?: string[]
    [key: string]: unknown
  }
}

export type TasksResponse = {
  ok: boolean
  generatedAt: string
  active: number
  tasks: Task[]
}
