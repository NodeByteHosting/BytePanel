import type { NextRequest } from 'next/server'

import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { safeNext } from '@/packages/core/lib/server/auth'
import { clearSessionToken } from '@/packages/core/lib/server/session'

export async function GET(request: NextRequest) {
  await clearSessionToken()

  const params = new URLSearchParams({ expired: '1' })
  const next = safeNext(request.nextUrl.searchParams.get('next'))
  if (next) params.set('next', next)

  return relativeRedirect(`/login?${params}`)
}
