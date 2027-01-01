import type { NextRequest } from 'next/server'

import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { getPanelConfig, safeNext } from '@/packages/core/lib/server/auth'
import { backend } from '@/packages/core/lib/server/backend'
import { setOAuthPending } from '@/packages/core/lib/server/session'
import type { ApiResponse, OAuthStart, PanelConfig } from '@/packages/core/types/api'

export async function GET(request: NextRequest, { params }: { params: Promise<{ provider: string }> }) {
  const { provider } = await params
  const next = safeNext(request.nextUrl.searchParams.get('next'))
  const config = await getPanelConfig()

  if (!config.oauth_providers.includes(provider as PanelConfig['oauth_providers'][number])) {
    return relativeRedirect('/login')
  }

  let start: OAuthStart
  try {
    const { data } = await backend<ApiResponse<OAuthStart>>(`auth/oauth/${provider}/redirect`, { method: 'POST', token: false })
    start = data
  } catch {
    return relativeRedirect('/login?oauth_error=oauth_failed')
  }

  await setOAuthPending({ state: start.state, provider, next })
  return relativeRedirect(start.url, 303)
}
