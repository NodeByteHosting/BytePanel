'use server'

import { revalidatePath } from 'next/cache'

import { backend } from '@/packages/core/lib/server/backend'
import type {
  AdminInvoiceOptions,
  AdminServiceOptions,
  AdminUserRef,
  AdminUserRow,
} from '@/packages/core/types/admin'
import type { ApiResponse, Paginated } from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

import {
  type ActionResult,
  type SaveResult,
  errorMessage,
  saveFailure,
} from './action-utils'

async function savedMessage(key = 'saved') {
  const t = await getTranslations('admin.common')
  return t(key)
}

async function run<T>(
  call: () => Promise<T>,
  revalidate: string[]
): Promise<ActionResult<T>> {
  try {
    const data = await call()
    for (const path of revalidate) revalidatePath(path)
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

async function submit<T>(
  call: () => Promise<T>,
  revalidate: string[]
): Promise<SaveResult<T>> {
  try {
    const data = await call()
    for (const path of revalidate) revalidatePath(path)
    return { ok: true, data, message: await savedMessage() }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function searchUsersAction(
  search: string
): Promise<AdminUserRef[]> {
  try {
    const { data } = await backend<Paginated<AdminUserRow>>('admin/users', {
      query: { search: search.trim() || undefined, per_page: 8 },
    })
    return data.map(({ id, name, email }) => ({ id, name, email }))
  } catch {
    return []
  }
}

export async function serviceOptionsAction(
  userId: number | null
): Promise<AdminServiceOptions | null> {
  try {
    const { data } = await backend<ApiResponse<AdminServiceOptions>>(
      'admin/services/options',
      { query: { user_id: userId ?? undefined } }
    )
    return data
  } catch {
    return null
  }
}

export async function invoiceOptionsAction(
  userId: number | null
): Promise<AdminInvoiceOptions | null> {
  try {
    const { data } = await backend<ApiResponse<AdminInvoiceOptions>>(
      'admin/invoices/options',
      { query: { user_id: userId ?? undefined } }
    )
    return data
  } catch {
    return null
  }
}

export interface NewUserPayload {
  first_name: string
  last_name: string
  email: string
  password: string | null
  email_verified: boolean
  send_reset: boolean
}

export async function createUserAction(payload: NewUserPayload) {
  return submit(async () => {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      'admin/users',
      { method: 'POST', body: { ...payload } }
    )
    return { id: data.id }
  }, ['/admin/users'])
}

export async function deleteUserAction(userId: number) {
  return run(async () => {
    await backend(`admin/users/${userId}`, { method: 'DELETE' })
    return null
  }, ['/admin/users'])
}

export async function setCreditAction(
  userId: number,
  currency_code: string,
  amount: string
) {
  return submit(async () => {
    await backend(`admin/users/${userId}/credits`, {
      method: 'PUT',
      body: { currency_code, amount },
    })
    return null
  }, [`/admin/users/${userId}`])
}

export async function resetTwoFactorAction(userId: number) {
  return run(async () => {
    await backend(`admin/users/${userId}/two-factor/reset`, {
      method: 'POST',
    })
    return null
  }, [`/admin/users/${userId}`])
}

export async function sendPasswordResetAction(userId: number) {
  return run(async () => {
    await backend(`admin/users/${userId}/password-reset`, { method: 'POST' })
    return null
  }, [])
}

export interface ServicePayload {
  user_id?: number
  product_id: number
  plan_id: number
  currency_code: string
  quantity: number
  price: string | null
  status: string
  expires_at: string | null
  coupon_id: number | null
  billing_agreement_id?: number | null
  subscription_id?: string | null
  configs: { option_id: number; value_id: number }[]
  create_invoice?: boolean
  send_email?: boolean
  provision?: boolean
  notify?: boolean
  recalculate_price?: boolean
}

export async function createServiceAction(payload: ServicePayload) {
  return submit(async () => {
    const { data } = await backend<
      ApiResponse<{ id: number; invoice_id: number | null; note: string | null }>
    >('admin/services', { method: 'POST', body: { ...payload } })
    return data
  }, ['/admin/services'])
}

export async function updateServiceDetailsAction(
  serviceId: number,
  payload: ServicePayload
) {
  return submit(async () => {
    await backend(`admin/services/${serviceId}`, {
      method: 'PATCH',
      body: { ...payload },
    })
    return null
  }, [`/admin/services/${serviceId}`])
}

export async function deleteServiceAction(
  serviceId: number,
  terminate: boolean
) {
  return run(async () => {
    const { data } = await backend<ApiResponse<{ note: string | null }>>(
      `admin/services/${serviceId}`,
      { method: 'DELETE', body: { terminate } }
    )
    return data
  }, ['/admin/services'])
}

export interface InvoiceItemPayload {
  id: number | null
  description: string
  price: string
  quantity: number
  service_id: number | null
}

export interface InvoicePayload {
  user_id?: number
  currency_code?: string
  due_at: string
  number: string | null
  send_email?: boolean
  items?: InvoiceItemPayload[]
}

export async function createInvoiceAction(payload: InvoicePayload) {
  return submit(async () => {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      'admin/invoices',
      { method: 'POST', body: { ...payload } }
    )
    return { id: data.id }
  }, ['/admin/invoices'])
}

export async function updateInvoiceAction(
  invoiceId: number,
  payload: InvoicePayload
) {
  return submit(async () => {
    await backend(`admin/invoices/${invoiceId}`, {
      method: 'PATCH',
      body: { ...payload },
    })
    return null
  }, [`/admin/invoices/${invoiceId}`])
}

export async function deleteInvoiceAction(invoiceId: number) {
  return run(async () => {
    await backend(`admin/invoices/${invoiceId}`, { method: 'DELETE' })
    return null
  }, ['/admin/invoices'])
}

export async function resendInvoiceAction(invoiceId: number) {
  return run(async () => {
    await backend(`admin/invoices/${invoiceId}/resend`, { method: 'POST' })
    return null
  }, [])
}

export async function createTicketAction(
  formData: FormData
): Promise<SaveResult<{ id: number }>> {
  const body = new FormData()
  for (const key of [
    'user_id',
    'subject',
    'priority',
    'department',
    'service_id',
    'assigned_to',
    'message',
  ]) {
    const value = formData.get(key)
    if (typeof value === 'string' && value !== '' && value !== 'none')
      body.set(key, value)
  }
  for (const file of formData.getAll('attachments')) {
    if (file instanceof File && file.size > 0)
      body.append('attachments[]', file, file.name)
  }

  return submit(async () => {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      'admin/tickets',
      { method: 'POST', body }
    )
    return { id: data.id }
  }, ['/admin/tickets'])
}

export async function deleteTicketAction(ticketId: number) {
  return run(async () => {
    await backend(`admin/tickets/${ticketId}`, { method: 'DELETE' })
    return null
  }, ['/admin/tickets'])
}
