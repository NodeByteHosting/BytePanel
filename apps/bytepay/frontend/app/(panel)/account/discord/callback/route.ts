import { revalidatePath } from 'next/cache'
import type { NextRequest } from 'next/server'

import { relativeRedirect } from '@/packages/core/lib/relative-redirect'
import { BackendError, backend } from '@/packages/core/lib/server/backend'

const describe = (error: unknown) =>
  error instanceof BackendError
    ? { status: error.status, message: error.message, errors: error.errors }
    : error

const back = (error?: string) =>
  relativeRedirect(
    error ? `/account/discord?error=${error}` : '/account/discord?linked=1',
    303
  )

export async function GET(request: NextRequest) {
  const query = request.nextUrl.searchParams
  const code = query.get('code')
  const state = query.get('state')

  if (query.get('error') || !code || !state) return back('cancelled')

  try {
    await backend('account/discord/callback', {
      method: 'POST',
      body: { code, state },
    })
  } catch (error) {
    console.error('[discord-link] callback failed', describe(error))
    if (error instanceof BackendError && error.isValidation) {
      const fields = Object.keys(error.errors)
      if (fields.includes('state')) {
        const message = error.errors.state?.[0] ?? ''
        return back(message.includes('/link') ? 'wrong_account' : 'expired')
      }
      if (
        fields.includes('code') &&
        (error.errors.code?.[0] ?? '').includes('another')
      )
        return back('taken')
    }
    return back('failed')
  }

  revalidatePath('/', 'layout')
  return back()
}
