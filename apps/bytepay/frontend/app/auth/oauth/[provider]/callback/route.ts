import { revalidatePath } from 'next/cache'
import type { NextRequest } from 'next/server'

import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { safeNext } from '@/packages/core/lib/server/auth'
import { backend, BackendError } from '@/packages/core/lib/server/backend'
import { setSessionToken, setTwoFactorChallenge, takeOAuthPending } from '@/packages/core/lib/server/session'
import type { ApiResponse, LoginResult } from '@/packages/core/types/api'

const KNOWN_ERRORS = new Set(['account_not_registered', 'oauth_unverified', 'oauth_expired', 'oauth_failed'])

function backToLogin(code: string, provider: string) {
  const params = new URLSearchParams({ oauth_error: KNOWN_ERRORS.has(code) ? code : 'oauth_failed', provider })
  return relativeRedirect(`/login?${params}`, 303)
}

export async function GET(request: NextRequest, { params }: { params: Promise<{ provider: string }> }) {
  const { provider } = await params
  const query = request.nextUrl.searchParams
  const pending = await takeOAuthPending()

  if (!pending || pending.provider !== provider || query.get('state') !== pending.state) {
    return backToLogin('oauth_expired', provider)
  }

  const code = query.get('code')
  if (!code) return relativeRedirect('/login', 303)

  let result: LoginResult
  try {
    const { data } = await backend<ApiResponse<LoginResult>>(`auth/oauth/${provider}/callback`, {
      method: 'POST',
      token: false,
      body: { code, state: pending.state },
    })
    result = data
  } catch (error) {
    return backToLogin(error instanceof BackendError && error.code ? error.code : 'oauth_failed', provider)
  }

  const next = safeNext(pending.next)

  if ('two_factor_required' in result) {
    await setTwoFactorChallenge({ challenge: result.challenge, next }, result.expires_in)
    return relativeRedirect('/two-factor', 303)
  }

  await setSessionToken(result.token, result.expires_at)
  revalidatePath('/', 'layout')
  return relativeRedirect(next ?? '/dashboard', 303)
}
