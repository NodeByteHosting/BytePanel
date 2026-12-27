import type { NextRequest } from 'next/server'

import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { BackendError, backend } from '@/packages/core/lib/server/backend'
import { getRequestContext } from '@/packages/core/lib/server/request-context'
import type { ApiResponse } from '@/packages/core/types/api'

const describe = (error: unknown) =>
  error instanceof BackendError
    ? { status: error.status, message: error.message, errors: error.errors }
    : error

export async function GET(request: NextRequest) {
  const { origin } = await getRequestContext()
  if (!origin) {
    console.error('[discord-link] start: no trusted origin for this request; check ALLOWED_HOSTS')
    return relativeRedirect('/account/discord?error=failed', 303)
  }

  const botState = request.nextUrl.searchParams.get('state')

  try {
    const { data } = await backend<ApiResponse<{ url: string }>>(
      'account/discord/link',
      {
        method: 'POST',
        body: {
          redirect_uri: `${origin}/account/discord/callback`,
          bot_state: botState || undefined,
        },
      }
    )
    return relativeRedirect(data.url, 303)
  } catch (error) {
    console.error('[discord-link] start failed', describe(error))
    const expired =
      error instanceof BackendError &&
      error.isValidation &&
      'bot_state' in error.errors
    return relativeRedirect(
      `/account/discord?error=${expired ? 'expired' : 'failed'}`,
      303
    )
  }
}
