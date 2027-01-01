import { type NextRequest, NextResponse } from 'next/server'

import {
  PATHNAME_HEADER,
  SESSION_COOKIE_NAMES,
} from '@/packages/core/lib/session-cookies'

export const REFERRAL_COOKIE = 'nb_ref'
const REFERRAL_PATTERN = /^[A-Za-z0-9]{5,25}$/
const REFERRAL_DAYS = 30
const SOCIAL_IMAGE = /\/(?:opengraph|twitter)-image(?:-[\w-]+)?(?:\.\w+)?$/

function recordVisit(code: string, request: NextRequest) {
  const base = (process.env.BACKEND_URL || process.env.PAYMENTER_URL)?.replace(/\/+$/, '')
  const key = process.env.BACKEND_PANEL_KEY || process.env.PAYMENTER_PANEL_KEY
  if (!base || !key) return
  const ip =
    process.env.TRUST_PROXY === 'true'
      ? (request.headers.get('cf-connecting-ip') ??
        request.headers.get('x-real-ip') ??
        request.headers.get('x-forwarded-for')?.split(',')[0]?.trim())
      : null
  void fetch(`${base}/api/v1/client/affiliates/visit`, {
    method: 'POST',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
      'X-Panel-Key': key,
      ...(ip ? { 'X-Panel-Client-IP': ip } : {}),
    },
    body: JSON.stringify({ code }),
    signal: AbortSignal.timeout(3000),
  }).catch(() => {})
}

const GUEST_PATHS = [
  '/',
  '/login',
  '/register',
  '/two-factor',
  '/forgot-password',
  '/reset-password',
  '/verify-email',
  '/auth/',
  '/store',
  '/help',
  '/announcements',
  '/looking-glass',
  '/free-trial',
  '/cart',
]

export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl
  const hasSession = SESSION_COOKIE_NAMES.some((name) =>
    request.cookies.has(name)
  )
  const isGuestPath =
    SOCIAL_IMAGE.test(pathname) ||
    GUEST_PATHS.some(
      (path) =>
        pathname === path ||
        (path !== '/' &&
          pathname.startsWith(path.endsWith('/') ? path : `${path}/`))
    )

  if (!hasSession && !isGuestPath) {
    const login = request.nextUrl.clone()
    login.pathname = '/login'
    login.search =
      pathname !== '/'
        ? `?${new URLSearchParams({ next: pathname + search })}`
        : ''
    return NextResponse.redirect(login)
  }

  const requestHeaders = new Headers(request.headers)
  requestHeaders.set(PATHNAME_HEADER, pathname + search)

  const response = NextResponse.next({ request: { headers: requestHeaders } })

  const ref = request.nextUrl.searchParams.get('ref')
  if (
    ref &&
    REFERRAL_PATTERN.test(ref) &&
    request.cookies.get(REFERRAL_COOKIE)?.value !== ref
  ) {
    response.cookies.set(REFERRAL_COOKIE, ref, {
      httpOnly: true,
      sameSite: 'lax',
      secure: request.nextUrl.protocol === 'https:',
      path: '/',
      maxAge: 60 * 60 * 24 * REFERRAL_DAYS,
    })
    recordVisit(ref, request)
  }

  return response
}

export const config = {
  matcher: [
    '/((?!_next/static|_next/image|favicon.ico|logo.png|logo.svg|robots.txt).*)',
  ],
}
