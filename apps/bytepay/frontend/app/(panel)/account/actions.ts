'use server'

import { revalidatePath } from 'next/cache'

import type { FormState } from '@/packages/core/lib/form-state'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { backend } from '@/packages/core/lib/server/backend'
import { getTranslations } from 'next-intl/server'

export async function updateProfileAction(
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    first_name: field(formData, 'first_name'),
    last_name: field(formData, 'last_name'),
    email: field(formData, 'email'),
  }

  const properties: Record<string, string> = {}
  for (const [name, value] of formData.entries()) {
    const match = /^properties\[(.+)\]$/.exec(name)
    if (match && typeof value === 'string') properties[match[1]] = value
  }

  try {
    await backend('account', {
      method: 'PATCH',
      body: { ...values, properties },
    })
  } catch (error) {
    return toFormState(error, {
      ...values,
      ...Object.fromEntries(
        Object.entries(properties).map(([key, value]) => [
          `properties[${key}]`,
          value,
        ])
      ),
    })
  }

  revalidatePath('/', 'layout')
  const t = await getTranslations('common')
  return { success: t('saved') }
}
