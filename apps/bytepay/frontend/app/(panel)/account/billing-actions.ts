'use server'

import { revalidatePath } from 'next/cache'
import { cookies } from 'next/headers'
import { redirect } from 'next/navigation'

import type { FormState } from '@/packages/core/lib/form-state'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type {
  ApiResponse,
  NotificationPreference,
  PaymentMethodSetupAction,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

type ActionResult<T> = { ok: true; data: T } | { ok: false; error: string }

async function errorMessage(error: unknown): Promise<string> {
  const t = await getTranslations('errors')
  if (
    error instanceof BackendError &&
    error.status < 500 &&
    !error.isUnauthenticated
  )
    return error.message
  if (error instanceof BackendError && error.code === 'unavailable')
    return t('unavailable')
  return t('unexpected')
}

export async function depositCreditAction(
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    currency: field(formData, 'currency'),
    amount: field(formData, 'amount'),
  }

  let invoiceId: number
  try {
    const { data } = await backend<ApiResponse<{ invoice_id: number }>>(
      'account/credits',
      {
        method: 'POST',
        body: {
          ...values,
          flp_checksum: (await cookies()).get('flp_checksum')?.value,
        },
      }
    )
    invoiceId = data.invoice_id
  } catch (error) {
    return toFormState(error, values)
  }

  revalidatePath('/invoices')
  redirect(`/invoices/${invoiceId}?pay=1`)
}

export async function startPaymentMethodSetupAction(
  gatewayId: number
): Promise<ActionResult<PaymentMethodSetupAction>> {
  try {
    const { data } = await backend<
      ApiResponse<{ action: PaymentMethodSetupAction }>
    >('account/payment-methods/setup', {
      method: 'POST',
      body: { gateway_id: gatewayId },
    })
    return { ok: true, data: data.action }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function confirmPaymentMethodAction(
  gatewayId: number,
  reference: string
): Promise<ActionResult<null>> {
  try {
    await backend('account/payment-methods/confirm', {
      method: 'POST',
      body: { gateway_id: gatewayId, reference },
    })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath('/account/payment-methods')
  return { ok: true, data: null }
}

export async function removePaymentMethodAction(
  methodId: string
): Promise<ActionResult<null>> {
  try {
    await backend(`account/payment-methods/${encodeURIComponent(methodId)}`, {
      method: 'DELETE',
    })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath('/account/payment-methods')
  revalidatePath('/services', 'layout')
  return { ok: true, data: null }
}

export async function updateNotificationsAction(
  preferences: Record<
    string,
    { mail_enabled: boolean; in_app_enabled: boolean }
  >
): Promise<ActionResult<NotificationPreference[]>> {
  try {
    const { data } = await backend<ApiResponse<NotificationPreference[]>>(
      'account/notifications',
      {
        method: 'PUT',
        body: { preferences },
      }
    )
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}
