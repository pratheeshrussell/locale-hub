import type { AuthResponse } from '@/types/api'

export class ApiError extends Error {
  status: number
  code?: string
  details?: Record<string, string>
  current?: unknown

  constructor(
    status: number,
    message: string,
    code?: string,
    details?: Record<string, string>,
    current?: unknown,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
    this.current = current
  }
}

let accessToken: string | null = null
let refreshPromise: Promise<string | null> | null = null
let onAuthCleared: (() => void) | null = null

export function setAccessToken(token: string | null) {
  accessToken = token
}

export function getAccessToken(): string | null {
  return accessToken
}

export function registerAuthClearedHandler(cb: () => void) {
  onAuthCleared = cb
}

async function tryRefreshToken(): Promise<string | null> {
  if (refreshPromise) return refreshPromise
  refreshPromise = (async () => {
    try {
      const resp = await fetch('/api/admin/auth/refresh', {
        method: 'POST',
        credentials: 'include',
      })
      if (!resp.ok) {
        accessToken = null
        onAuthCleared?.()
        return null
      }
      const data = (await resp.json()) as AuthResponse
      accessToken = data.accessToken
      return data.accessToken
    } catch {
      accessToken = null
      return null
    } finally {
      refreshPromise = null
    }
  })()
  return refreshPromise
}

export interface RequestOptions {
  method?: string
  body?: unknown
  rawBody?: string | FormData
  headers?: Record<string, string>
  skipAuth?: boolean
  responseType?: 'json' | 'text'
}

export async function apiRequest<T = unknown>(path: string, opts: RequestOptions = {}): Promise<T> {
  const exec = async (token: string | null): Promise<Response> => {
    const headers: Record<string, string> = { ...opts.headers }
    if (!opts.skipAuth && token) {
      headers['Authorization'] = `Bearer ${token}`
    }

    let body: BodyInit | undefined
    if (opts.rawBody !== undefined) {
      body = opts.rawBody
      if (typeof opts.rawBody === 'string' && !headers['Content-Type']) {
        headers['Content-Type'] = 'application/json'
      }
    } else if (opts.body !== undefined) {
      headers['Content-Type'] = 'application/json'
      body = JSON.stringify(opts.body)
    }

    return fetch(path, {
      method: opts.method ?? 'GET',
      headers,
      body,
      credentials: 'include',
    })
  }

  let resp = await exec(accessToken)

  if (resp.status === 401 && !opts.skipAuth && !path.startsWith('/api/admin/auth/')) {
    const newToken = await tryRefreshToken()
    if (newToken) {
      resp = await exec(newToken)
    }
  }

  if (resp.status === 204) {
    return undefined as T
  }

  if (!resp.ok) {
    let msg = `Request failed (${resp.status})`
    let code: string | undefined
    let details: Record<string, string> | undefined
    let current: unknown
    try {
      const data = (await resp.json()) as {
        error?: string
        code?: string
        details?: Record<string, string>
        current?: unknown
      }
      if (data.error) msg = data.error
      code = data.code
      details = data.details
      current = data.current
    } catch {
      // keep default error message
    }
    throw new ApiError(resp.status, msg, code, details, current)
  }

  if (opts.responseType === 'text') {
    return (await resp.text()) as T
  }
  return (await resp.json()) as T
}
