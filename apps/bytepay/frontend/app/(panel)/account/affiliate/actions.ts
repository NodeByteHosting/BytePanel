'use server'

import { revalidatePath } from 'next/cache'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import { getTranslations } from 'next-intl/server'

export async function joinAffiliateAction(
  code: string | null
): Promise<{ ok: true } | { ok: false; error: string }> {
  try {
    await backend('account/affiliate', {
      method: 'POST',
      body: code ? { code } : {},
    })
  } catch (error) {
    if (
      error instanceof BackendError &&
      (error.isValidation || error.status === 422)
    )
      return {
        ok: false,
        error: Object.values(error.errors)[0]?.[0] ?? error.message,
      }
    const t = await getTranslations('errors')
    return { ok: false, error: t('unexpected') }
  }
  revalidatePath('/account/affiliate')
  return { ok: true }
}
