'use server'

import { redirect } from 'next/navigation'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type { ApiResponse } from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

export async function decideAuthorizationAction(
  decision: 'approve' | 'deny',
  query: Record<string, string>
): Promise<{ error: string }> {
  let target: string
  try {
    const { data } = await backend<ApiResponse<{ redirect: string }>>(
      `oauth/authorize/${decision}`,
      { method: 'POST', body: { query } }
    )
    target = data.redirect
  } catch (error) {
    if (error instanceof BackendError && error.code !== 'unavailable')
      return { error: error.message }
    const t = await getTranslations('errors')
    return { error: t('unexpected') }
  }
  redirect(target)
}
