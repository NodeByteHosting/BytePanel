'use server'

import { revalidatePath } from 'next/cache'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type {
  ApiResponse,
  ConfirmResult,
  PayResult,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

type ActionResult<T> = { ok: true; data: T } | { ok: false; error: string }

export interface PayRequest {
  method: 'credit' | 'gateway' | 'saved'
  gatewayId?: number
  billingAgreementId?: string
  setAsDefault?: boolean
}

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

export async function payInvoiceAction(
  invoiceId: number,
  request: PayRequest
): Promise<ActionResult<PayResult>> {
  try {
    const { data } = await backend<ApiResponse<PayResult>>(
      `invoices/${invoiceId}/pay`,
      {
        method: 'POST',
        body: {
          method: request.method,
          gateway_id: request.gatewayId,
          billing_agreement_id: request.billingAgreementId,
          set_as_default: request.setAsDefault ?? false,
        },
      }
    )
    if (data.status !== 'action_required')
      revalidatePath(`/invoices/${invoiceId}`)
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function confirmPaymentAction(
  invoiceId: number,
  reference?: string
): Promise<ActionResult<ConfirmResult>> {
  try {
    const { data } = await backend<ApiResponse<ConfirmResult>>(
      `invoices/${invoiceId}/confirm`,
      {
        method: 'POST',
        body: { reference: reference || null },
      }
    )
    if (data.status !== 'pending') revalidatePath(`/invoices/${invoiceId}`)
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}
