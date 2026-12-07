export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

type Options = {
  method?: string
  json?: unknown
  body?: BodyInit
  redirect?: boolean
}

export async function api<T>(path: string, opts: Options = {}): Promise<T> {
  const headers = new Headers()
  let body = opts.body
  if (opts.json !== undefined) {
    headers.set('Content-Type', 'application/json')
    body = JSON.stringify(opts.json)
  }
  const method = opts.method ?? (body !== undefined ? 'POST' : 'GET')
  const res = await fetch(path, { method, headers, body, credentials: 'same-origin' })
  if (res.status === 401 && opts.redirect !== false && !path.startsWith('/api/auth/')) {
    window.location.assign('/login')
  }
  const text = await res.text()
  const data = text ? (JSON.parse(text) as { error?: string }) : null
  if (!res.ok) {
    throw new ApiError(res.status, data?.error || 'Something went wrong')
  }
  return data as T
}

export function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : 'Something went wrong'
}
