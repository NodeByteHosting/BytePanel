'use server'

import { revalidatePath } from 'next/cache'

import type { FormState } from '@/packages/core/lib/form-state'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { backend } from '@/packages/core/lib/server/backend'
import type { AdminServiceAction } from '@/packages/core/types/admin'
import type { ApiResponse } from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

import { type ActionResult, errorMessage } from './action-utils'

async function saved(): Promise<FormState> {
  const t = await getTranslations('admin.common')
  return { success: t('saved') }
}

export async function updateUserAction(
  userId: number,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    first_name: field(formData, 'first_name'),
    last_name: field(formData, 'last_name'),
    email: field(formData, 'email'),
  }
  const role = formData.get('role_id')

  try {
    await backend(`admin/users/${userId}`, {
      method: 'PATCH',
      body: {
        ...values,
        email_verified: formData.get('email_verified') === 'on',
        ...(role !== null
          ? { role_id: role === 'none' ? null : Number(role) }
          : {}),
      },
    })
  } catch (error) {
    return toFormState(error, values)
  }

  revalidatePath(`/admin/users/${userId}`)
  return saved()
}

export async function serviceAction(
  serviceId: number,
  action: AdminServiceAction,
  notify: boolean
): Promise<ActionResult<{ status: string; note: string | null }>> {
  try {
    const { data } = await backend<
      ApiResponse<{ status: string; note: string | null }>
    >(`admin/services/${serviceId}/actions`, {
      method: 'POST',
      body: { action, notify },
    })
    revalidatePath(`/admin/services/${serviceId}`)
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function addPaymentAction(
  invoiceId: number,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    amount: field(formData, 'amount'),
    gateway_id: field(formData, 'gateway_id'),
    reference: field(formData, 'reference'),
  }

  try {
    await backend(`admin/invoices/${invoiceId}/payments`, {
      method: 'POST',
      body: {
        amount: values.amount,
        gateway_id:
          values.gateway_id && values.gateway_id !== 'manual'
            ? Number(values.gateway_id)
            : null,
        reference: values.reference || null,
      },
    })
  } catch (error) {
    return toFormState(error, values)
  }

  revalidatePath(`/admin/invoices/${invoiceId}`)
  const t = await getTranslations('admin.invoices')
  return { success: t('paymentRecorded') }
}

export async function cancelInvoiceAction(
  invoiceId: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/invoices/${invoiceId}/cancel`, { method: 'POST' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath(`/admin/invoices/${invoiceId}`)
  return { ok: true, data: null }
}

export async function replyTicketAction(
  ticketId: number,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const message = field(formData, 'message')

  const body = new FormData()
  body.set('message', message)
  if (formData.get('intent') === 'close') body.set('close', '1')
  for (const file of formData.getAll('attachments')) {
    if (file instanceof File && file.size > 0)
      body.append('attachments[]', file, file.name)
  }

  try {
    await backend(`admin/tickets/${ticketId}/messages`, {
      method: 'POST',
      body,
    })
  } catch (error) {
    return toFormState(error, { message })
  }

  revalidatePath(`/admin/tickets/${ticketId}`)
  const t = await getTranslations('admin.tickets')
  return { success: t('sent') }
}

export async function updateTicketAction(
  ticketId: number,
  changes: {
    status?: string
    priority?: string
    department?: string | null
    assigned_to?: number | null
  }
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/tickets/${ticketId}`, {
      method: 'PATCH',
      body: changes,
    })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath(`/admin/tickets/${ticketId}`)
  return { ok: true, data: null }
}

export async function updateProductAction(
  productId: number,
  changes: { hidden?: boolean; stock?: number | null }
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/products/${productId}`, {
      method: 'PATCH',
      body: changes,
    })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/products')
  return { ok: true, data: null }
}
