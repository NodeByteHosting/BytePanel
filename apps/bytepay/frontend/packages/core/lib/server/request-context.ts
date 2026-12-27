import { headers } from 'next/headers'

import 'server-only'

import { env } from './env'

export interface RequestContext {
  ip: string | null
  userAgent: string | null
  origin: string | null
  secure: boolean
}

export function isAllowedHost(host: string): boolean {
  const allowed = env.allowedHosts
  if (allowed.length === 0) return !env.isProduction

  const name = host.toLowerCase()
  return allowed.some((pattern) => {
    if (pattern.startsWith('*.')) {
      const suffix = pattern.slice(1) // ".nodebyte.host"
      const label = name.slice(0, -suffix.length)
      return name.endsWith(suffix) && label.length > 0 && !label.includes('.')
    }
    return name === pattern
  })
}

function first(value: string | null): string | null {
  return value?.split(',')[0]?.trim() || null
}

export async function getRequestContext(): Promise<RequestContext> {
  const h = await headers()
  const trust = env.trustProxy

  const hostHeader =
    (trust && first(h.get('x-forwarded-host'))) || h.get('host') || ''
  const hostname = hostHeader.replace(/:\d+$/, '')
  const proto =
    (trust && first(h.get('x-forwarded-proto'))) ||
    (env.isProduction ? 'https' : 'http')

  const ip = trust
    ? first(h.get('cf-connecting-ip')) ||
      first(h.get('x-real-ip')) ||
      first(h.get('x-forwarded-for'))
    : null

  return {
    ip,
    userAgent: h.get('user-agent'),
    origin:
      hostname && isAllowedHost(hostname) ? `${proto}://${hostHeader}` : null,
    secure: proto === 'https',
  }
}
