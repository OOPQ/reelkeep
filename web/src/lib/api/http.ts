import type { AppState } from '@/types'

type ErrorBody = {
  code?: string
  message?: string
  error?: string
  retryable?: boolean
  requestId?: string
}

export class ApiError extends Error {
  code: string
  retryable: boolean
  requestId?: string
  status: number

  constructor(message: string, opts: { code?: string; retryable?: boolean; requestId?: string; status: number }) {
    super(message)
    this.name = 'ApiError'
    this.code = opts.code || 'request_failed'
    this.retryable = opts.retryable ?? false
    this.requestId = opts.requestId
    this.status = opts.status
  }
}

async function errorFrom(res: Response): Promise<ApiError> {
  let body: ErrorBody = {}
  try {
    body = await res.json() as ErrorBody
  } catch {
    // 非 JSON 错误响应保留 HTTP 状态描述
  }
  return new ApiError(body.message || body.error || `HTTP ${res.status}`, {
    code: body.code,
    retryable: body.retryable,
    requestId: body.requestId || res.headers.get('X-Request-Id') || undefined,
    status: res.status,
  })
}

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) throw await errorFrom(res)
  return res.json() as Promise<T>
}

let lastRowsRev = 0

export async function fetchState(signal?: AbortSignal, rowsRev = lastRowsRev): Promise<AppState> {
  const suffix = rowsRev > 0 ? `?rowsRev=${rowsRev}` : ''
  const res = await fetch(`/api/state${suffix}`, { signal, cache: 'no-store' })
  const data = await json<AppState>(res)
  if (typeof data.rowsRev === 'number') lastRowsRev = data.rowsRev
  return data
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, { signal, cache: 'no-store' })
  return json<T>(res)
}

export async function post<T>(path: string, body: unknown): Promise<T> {
  const res = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  return json<T>(res)
}

// del 发送 DELETE；带 body 时按 JSON 提交（批量删除接口用）。
export async function del<T>(path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method: 'DELETE' }
  if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' }
    init.body = JSON.stringify(body)
  }
  const res = await fetch(path, init)
  return json<T>(res)
}

// 业务错误仍走 HTTP 200 + ok:false；新代码用它统一转成 ApiError。
export function assertApiOk<T extends { ok?: boolean } & ErrorBody>(body: T): T {
  if (body.ok === false) {
    throw new ApiError(body.message || body.error || '请求失败', {
      code: body.code,
      retryable: body.retryable,
      requestId: body.requestId,
      status: 200,
    })
  }
  return body
}
