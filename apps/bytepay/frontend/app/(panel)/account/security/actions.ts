'use server'

import { revalidatePath } from 'next/cache'

import type { FormState } from '@/packages/core/lib/form-state'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { backend } from '@/packages/core/lib/server/backend'
import type {
  ApiMessage,
  ApiResponse,
  TwoFactorSetup,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

const PATH = '/account/security'

export async function changePasswordAction(
  _: FormState,
  formData: FormData
): Promise<FormState> {
  try {
    const { message } = await backend<ApiMessage>('account/password', {
      method: 'PUT',
      body: {
        current_password: field(formData, 'current_password'),
        password: field(formData, 'password'),
        password_confirmation: field(formData, 'password_confirmation'),
      },
    })
    revalidatePath(PATH)
    return { success: message }
  } catch (error) {
    return toFormState(error)
  }
}

export async function startTwoFactorSetupAction(): Promise<
  { ok: true; data: TwoFactorSetup } | { ok: false; error: string }
> {
  try {
    const { data } = await backend<ApiResponse<TwoFactorSetup>>(
      'account/two-factor/setup',
      { method: 'POST' }
    )
    return { ok: true, data }
  } catch (error) {
    const state = await toFormState(error)
    return {
      ok: false,
      error: state.error ?? (await getTranslations('errors'))('unexpected'),
    }
  }
}

export async function enableTwoFactorAction(
  _: FormState,
  formData: FormData
): Promise<FormState> {
  try {
    const { message } = await backend<ApiMessage>(
      'account/two-factor/enable',
      {
        method: 'POST',
        body: { code: field(formData, 'code') },
      }
    )
    revalidatePath(PATH)
    return { success: message }
  } catch (error) {
    return toFormState(error)
  }
}

export async function disableTwoFactorAction(
  _: FormState,
  formData: FormData
): Promise<FormState> {
  try {
    const { message } = await backend<ApiMessage>(
      'account/two-factor/disable',
      {
        method: 'POST',
        body: { password: field(formData, 'password') },
      }
    )
    revalidatePath(PATH)
    return { success: message }
  } catch (error) {
    return toFormState(error)
  }
}

export async function revokeSessionAction(sessionId: string) {
  await backend(`account/sessions/${encodeURIComponent(sessionId)}`, {
    method: 'DELETE',
  })
  revalidatePath(PATH)
}

export async function revokeOtherSessionsAction() {
  await backend('account/sessions', { method: 'DELETE' })
  revalidatePath(PATH)
}
