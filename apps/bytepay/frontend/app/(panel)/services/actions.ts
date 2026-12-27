'use server'

import { revalidatePath } from 'next/cache'
import { redirect } from 'next/navigation'

import type { FormState } from '@/packages/core/lib/form-state'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type {
  ApiMessage,
  ApiResponse,
  UpgradeOptions,
  UpgradeResult,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

export async function renameServiceAction(
  serviceId: number,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const label = field(formData, 'label').trim()

  try {
    await backend(`services/${serviceId}`, {
      method: 'PATCH',
      body: { label: label || null },
    })
  } catch (error) {
    return toFormState(error, { label })
  }

  revalidatePath(`/services/${serviceId}`)
  const t = await getTranslations('common')
  return { success: t('saved') }
}

export async function cancelServiceAction(
  serviceId: number,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    type: field(formData, 'type'),
    reason: field(formData, 'reason'),
  }

  try {
    const { message } = await backend<ApiMessage>(
      `services/${serviceId}/cancel`,
      { method: 'POST', body: values }
    )
    revalidatePath(`/services/${serviceId}`)
    return { success: message }
  } catch (error) {
    return toFormState(error, values)
  }
}

async function errorMessage(error: unknown) {
  if (
    error instanceof BackendError &&
    error.status < 500 &&
    !error.isValidation
  )
    return error.message
  if (error instanceof BackendError && error.isValidation)
    return Object.values(error.errors)[0]?.[0] ?? error.message
  return (await getTranslations('errors'))('unexpected')
}

export async function upgradePreviewAction(
  serviceId: number,
  productId: number,
  configOptions: Record<string, number | null>
): Promise<{ ok: true; data: UpgradeOptions } | { ok: false; error: string }> {
  try {
    const { data } = await backend<ApiResponse<UpgradeOptions>>(
      `services/${serviceId}/upgrade`,
      {
        query: Object.fromEntries([
          ['product_id', productId],
          ...Object.entries(configOptions).map(([id, value]) => [
            `config_options[${id}]`,
            value,
          ]),
        ]),
      }
    )
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function upgradeServiceAction(
  serviceId: number,
  productId: number,
  configOptions: Record<string, number | null>
): Promise<{ ok: false; error: string } | { ok: true; data: UpgradeResult }> {
  let result: UpgradeResult
  try {
    const { data } = await backend<ApiResponse<UpgradeResult>>(
      `services/${serviceId}/upgrade`,
      {
        method: 'POST',
        body: { product_id: productId, config_options: configOptions },
      }
    )
    result = data
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath(`/services/${serviceId}`)
  if (result.invoice_id) redirect(`/invoices/${result.invoice_id}?pay=1`)
  return { ok: true, data: result }
}

export async function serviceButtonAction(
  serviceId: number,
  fn: string
): Promise<{ ok: true; url: string | null } | { ok: false; error: string }> {
  try {
    const { data } = await backend<ApiResponse<{ url: string | null }>>(
      `services/${serviceId}/actions/${encodeURIComponent(fn)}`,
      {
        method: 'POST',
      }
    )
    revalidatePath(`/services/${serviceId}`)
    return { ok: true, url: data.url }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function setServicePaymentMethodAction(
  serviceId: number,
  methodId: string | null
): Promise<{ ok: true } | { ok: false; error: string }> {
  try {
    await backend(`services/${serviceId}/payment-method`, {
      method: 'PUT',
      body: { billing_agreement_id: methodId },
    })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath(`/services/${serviceId}`)
  revalidatePath('/account/payment-methods')
  return { ok: true }
}
