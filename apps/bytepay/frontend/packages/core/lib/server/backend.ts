import { cookies } from 'next/headers'

import {
  LOCALE_COOKIE,
  type Locale,
  defaultLocale,
  locales,
} from '@/packages/i18n/config'
import 'server-only'

import { env } from './env'
import { getRequestContext } from './request-context'
import { getCartId, getSessionToken } from './session'

export class BackendError extends Error {
  constructor(
    message: string,
    public readonly status: number,
    public readonly code: string | null = null,
    public readonly errors: Record<string, string[]> = {}
  ) {
    super(message)
    this.name = 'BackendError'
  }

  get isValidation() {
    return this.status === 422
  }

  get isUnauthenticated() {
    return this.status === 401 && this.code === 'unauthenticated'
  }

  get isNotFound() {
    return this.status === 404
  }
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  query?: Record<string, string | number | boolean | undefined | null>
  token?: string | false
  cart?: boolean
  raw?: ReadableStream<Uint8Array> | ArrayBuffer | Blob
  timeoutMs?: number
}

const TIMEOUT_MS = 15_000

export async function backendRaw(
  path: string,
  options: RequestOptions = {}
): Promise<Response> {
  const { method = 'GET', body, query, token, cart, raw, timeoutMs } = options
  const context = await getRequestContext()
  const bearer = token === false ? null : (token ?? (await getSessionToken()))

  const url = new URL(
    `${env.backendUrl}/api/v1/client/${path.replace(/^\/+/, '')}`
  )
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined && value !== null && value !== '')
      url.searchParams.set(
        key,
        typeof value === 'boolean' ? (value ? '1' : '0') : String(value)
      )
  }

  const headers: Record<string, string> = {
    Accept: 'application/json',
    'X-Panel-Key': env.panelKey,
  }
  const isForm = body instanceof FormData
  if (raw) headers['Content-Type'] = 'application/octet-stream'
  else if (body !== undefined && !isForm)
    headers['Content-Type'] = 'application/json'
  if (bearer) headers.Authorization = `Bearer ${bearer}`
  if (context.ip) headers['X-Panel-Client-IP'] = context.ip
  if (context.userAgent) headers['X-Panel-User-Agent'] = context.userAgent
  if (context.origin) headers['X-Panel-Origin'] = context.origin
  const cookieStore = await cookies()
  const locale = cookieStore.get(LOCALE_COOKIE)?.value
  headers['X-Panel-Locale'] = locales.includes(locale as Locale)
    ? (locale as Locale)
    : defaultLocale
  const referral = cookieStore.get('nb_ref')?.value
  if (referral && /^[A-Za-z0-9]{5,25}$/.test(referral))
    headers['X-Panel-Referral'] = referral
  if (cart) {
    const cartId = await getCartId()
    if (cartId) headers['X-Panel-Cart'] = cartId
  }

  try {
    return await fetch(url, {
      method,
      headers,
      body:
        raw ??
        (body === undefined ? undefined : isForm ? body : JSON.stringify(body)),
      cache: 'no-store',
      signal: AbortSignal.timeout(timeoutMs ?? TIMEOUT_MS),
      ...(raw instanceof ReadableStream ? { duplex: 'half' } : {}),
    } as RequestInit)
  } catch (error) {
    console.error(`[backend] ${method} ${url.pathname} failed`, error)
    throw new BackendError(
      'The billing service is unavailable. Please try again shortly.',
      503,
      'unavailable'
    )
  }
}

export async function toBackendError(
  response: Response,
  label: string
): Promise<BackendError> {
  const payload = await response.json().catch(() => null)
  if (response.status >= 500)
    console.error(`[backend] ${label} → ${response.status}`, payload)

  return new BackendError(
    payload?.message ?? `Request failed with status ${response.status}`,
    response.status,
    payload?.code ?? null,
    payload?.errors ?? {}
  )
}

export async function backend<T>(
  path: string,
  options: RequestOptions = {}
): Promise<T> {
  const response = await backendRaw(path, options)

  if (!response.ok)
    throw await toBackendError(response, `${options.method ?? 'GET'} ${path}`)
  if (response.status === 204) return undefined as T

  return (await response.json()) as T
}
