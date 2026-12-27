'use server'

import { revalidatePath } from 'next/cache'
import { cookies } from 'next/headers'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type { ApiResponse } from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

export async function startTrialAction(
  slug: string
): Promise<
  | { ok: true; serviceId: number; manual: boolean }
  | { ok: false; error: string }
> {
  try {
    const { data } = await backend<
      ApiResponse<{ service_id: number; manual: boolean; under_review?: boolean }>
    >(`free-trials/${encodeURIComponent(slug)}/activate`, {
      method: 'POST',
      body: { flp_checksum: (await cookies()).get('flp_checksum')?.value },
    })
    revalidatePath('/services')
    return {
      ok: true,
      serviceId: data.service_id,
      manual: data.manual || !!data.under_review,
    }
  } catch (error) {
    if (error instanceof BackendError && error.status === 422)
      return { ok: false, error: error.message }
    const t = await getTranslations('errors')
    return { ok: false, error: t('unexpected') }
  }
}
