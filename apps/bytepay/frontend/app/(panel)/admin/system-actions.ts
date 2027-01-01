'use server'

import { revalidatePath } from 'next/cache'

import { backend } from '@/packages/core/lib/server/backend'
import type { AdminApiKey, AdminOauthClient } from '@/packages/core/types/admin'
import type { ApiResponse } from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

import {
  type ActionResult,
  type SaveResult,
  errorMessage,
  saveFailure,
} from './action-utils'

export interface ApiKeyPayload {
  name: string
  ip_addresses: string[]
  permissions: string[]
  enabled: boolean
}

export async function saveApiKeyAction(
  id: number | null,
  payload: ApiKeyPayload
): Promise<SaveResult<AdminApiKey & { token?: string }>> {
  try {
    const { data } = await backend<
      ApiResponse<AdminApiKey & { token?: string }>
    >(id ? `admin/api-keys/${id}` : 'admin/api-keys', {
      method: id ? 'PUT' : 'POST',
      body: { ...payload },
    })
    revalidatePath('/admin/api-keys')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function deleteApiKeyAction(
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/api-keys/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/api-keys')
  return { ok: true, data: null }
}

export async function saveOauthClientAction(
  id: string | null,
  payload: { name: string; redirect_uris: string[] }
): Promise<SaveResult<AdminOauthClient & { secret?: string }>> {
  try {
    const { data } = await backend<
      ApiResponse<AdminOauthClient & { secret?: string }>
    >(id ? `admin/oauth-clients/${id}` : 'admin/oauth-clients', {
      method: id ? 'PUT' : 'POST',
      body: { ...payload },
    })
    revalidatePath('/admin/oauth-clients')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function regenerateOauthSecretAction(
  id: string
): Promise<ActionResult<{ secret: string }>> {
  try {
    const { data } = await backend<ApiResponse<{ secret: string }>>(
      `admin/oauth-clients/${id}/secret`,
      { method: 'POST' }
    )
    return { ok: true, data: { secret: data.secret } }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function deleteOauthClientAction(
  id: string
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/oauth-clients/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/oauth-clients')
  return { ok: true, data: null }
}

export interface LookingGlassPayload {
  name: string
  country_code: string
  city: string
  services: string[]
  test_host: string
  ipv4: string
  ipv6: string
  ping_url: string
  test_files: { label: string; url: string }[]
  enabled: boolean
  sort: number | null
}

export async function saveLookingGlassAction(
  id: number | null,
  payload: LookingGlassPayload
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      id ? `admin/looking-glass/${id}` : 'admin/looking-glass',
      {
        method: id ? 'PUT' : 'POST',
        body: {
          ...payload,
          country_code: payload.country_code || null,
          city: payload.city || null,
          test_host: payload.test_host || null,
          ipv4: payload.ipv4 || null,
          ipv6: payload.ipv6 || null,
          ping_url: payload.ping_url || null,
        },
      }
    )
    revalidatePath('/admin/looking-glass')
    revalidatePath('/looking-glass')
    revalidatePath('/', 'layout')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function deleteLookingGlassAction(
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/looking-glass/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/looking-glass')
  revalidatePath('/', 'layout')
  return { ok: true, data: null }
}

export async function syncLookingGlassAction(): Promise<
  ActionResult<{
    created: number
    updated: number
    servers: number
    errors: string[]
  }>
> {
  try {
    const { data } = await backend<
      ApiResponse<{
        created: number
        updated: number
        servers: number
        errors: string[]
      }>
    >('admin/looking-glass/sync', { method: 'POST' })
    revalidatePath('/admin/looking-glass')
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export interface CustomPropertyPayload {
  name: string
  key: string
  model: 'user'
  type: string
  description: string
  allowed_values: string[]
  validation: string
  non_editable: boolean
  required: boolean
  show_on_invoice: boolean
}

export async function saveCustomPropertyAction(
  id: number | null,
  payload: CustomPropertyPayload
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      id ? `admin/custom-properties/${id}` : 'admin/custom-properties',
      {
        method: id ? 'PUT' : 'POST',
        body: {
          ...payload,
          description: payload.description || null,
          validation: payload.validation || null,
        },
      }
    )
    revalidatePath('/admin/custom-properties')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function deleteCustomPropertyAction(
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/custom-properties/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/custom-properties')
  return { ok: true, data: null }
}

export async function cancelServiceAction(
  serviceId: number,
  payload: { type: 'end_of_period' | 'immediate'; reason: string }
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      `admin/services/${serviceId}/cancellation`,
      { method: 'POST', body: { ...payload, reason: payload.reason || null } }
    )
    revalidatePath(`/admin/services/${serviceId}`)
    revalidatePath('/admin/cancellations')
    const t = await getTranslations('admin.cancellations')
    return { ok: true, data, message: t('created') }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function withdrawCancellationAction(
  id: number,
  serviceId?: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/cancellations/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/cancellations')
  if (serviceId) revalidatePath(`/admin/services/${serviceId}`)
  return { ok: true, data: null }
}

export interface DedicatedImportPayload {
  source_id: string
  name: string
  description: string
  category_id: number | null
  markup: number
  billing_period: number
  billing_unit: string
  currency_code: string
  hidden: boolean
}

export async function importDedicatedAction(
  payload: DedicatedImportPayload
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      'admin/dedicated-import',
      {
        method: 'POST',
        body: { ...payload, description: payload.description || null },
      }
    )
    revalidatePath('/admin/products')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}
