'use server'

import { revalidatePath } from 'next/cache'
import { redirect } from 'next/navigation'

import type { FormState } from '@/packages/core/lib/form-state'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type {
  AdminCoupon,
  AdminExtensionDetail,
  AdminExtensionField,
  AdminPlanInput,
  AdminProductDetail,
  AdminSettings,
  ExtensionFieldValue,
  ExtensionKind,
} from '@/packages/core/types/admin'
import type { ApiResponse } from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

import {
  type ActionResult,
  type SaveResult,
  errorMessage,
  saveFailure,
} from './action-utils'

async function saved(): Promise<FormState> {
  const t = await getTranslations('admin.common')
  return { success: t('saved') }
}

const optional = (value: string) => (value.trim() === '' ? null : value.trim())

function couponValues(formData: FormData) {
  return {
    code: field(formData, 'code'),
    type: field(formData, 'type'),
    value: field(formData, 'value'),
    applies_to: field(formData, 'applies_to'),
    recurring: field(formData, 'recurring'),
    max_uses: field(formData, 'max_uses'),
    max_uses_per_user: field(formData, 'max_uses_per_user'),
    starts_at: field(formData, 'starts_at'),
    expires_at: field(formData, 'expires_at'),
  }
}

function couponBody(
  values: ReturnType<typeof couponValues>,
  formData: FormData
) {
  return {
    code: values.code.trim(),
    type: values.type,
    value: values.value,
    applies_to: values.applies_to,
    recurring: optional(values.recurring),
    max_uses: optional(values.max_uses),
    max_uses_per_user: optional(values.max_uses_per_user),
    starts_at: optional(values.starts_at),
    expires_at: optional(values.expires_at),
    product_ids: formData.getAll('product_ids').map(Number),
  }
}

export async function saveCouponAction(
  couponId: number | null,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = couponValues(formData)
  let id = couponId

  try {
    const { data } = await backend<ApiResponse<AdminCoupon>>(
      couponId ? `admin/coupons/${couponId}` : 'admin/coupons',
      {
        method: couponId ? 'PUT' : 'POST',
        body: couponBody(values, formData),
      }
    )
    id = data.id
  } catch (error) {
    return toFormState(error, values)
  }

  revalidatePath('/admin/coupons')
  if (!couponId) redirect(`/admin/coupons/${id}`)
  return saved()
}

export async function deleteCouponAction(
  couponId: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/coupons/${couponId}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath('/admin/coupons')
  return { ok: true, data: null }
}

export async function saveCurrencyAction(
  code: string | null,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    code: field(formData, 'code'),
    name: field(formData, 'name'),
    prefix: field(formData, 'prefix'),
    suffix: field(formData, 'suffix'),
    format: field(formData, 'format'),
  }

  try {
    await backend(code ? `admin/currencies/${code}` : 'admin/currencies', {
      method: code ? 'PUT' : 'POST',
      body: {
        ...(code ? {} : { code: values.code.trim() }),
        name: values.name.trim(),
        prefix: optional(values.prefix),
        suffix: optional(values.suffix),
        format: values.format,
      },
    })
  } catch (error) {
    return toFormState(error, values)
  }

  revalidatePath('/admin/currencies')
  return saved()
}

export async function deleteCurrencyAction(
  code: string
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/currencies/${code}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath('/admin/currencies')
  return { ok: true, data: null }
}

export async function saveTaxRateAction(
  taxRateId: number | null,
  _: FormState,
  formData: FormData
): Promise<FormState> {
  const values = {
    name: field(formData, 'name'),
    rate: field(formData, 'rate'),
    country: field(formData, 'country'),
  }

  try {
    await backend(
      taxRateId ? `admin/tax-rates/${taxRateId}` : 'admin/tax-rates',
      {
        method: taxRateId ? 'PUT' : 'POST',
        body: { ...values, name: values.name.trim() },
      }
    )
  } catch (error) {
    return toFormState(error, values)
  }

  revalidatePath('/admin/tax-rates')
  return saved()
}

export async function deleteTaxRateAction(
  taxRateId: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/tax-rates/${taxRateId}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath('/admin/tax-rates')
  return { ok: true, data: null }
}

type ExtensionSaveResult =
  | { ok: true; id: number; message: string }
  | { ok: false; error: string | null; fieldErrors: Record<string, string> }

const extensionPaths: Record<ExtensionKind, string> = {
  gateway: '/admin/gateways',
  server: '/admin/servers',
  other: '/admin/extensions',
}

export async function saveExtensionAction(
  type: ExtensionKind,
  id: number | null,
  payload: {
    extension?: string
    name: string
    enabled?: boolean
    settings: Record<string, ExtensionFieldValue>
  }
): Promise<ExtensionSaveResult> {
  let savedId = id
  try {
    const { data } = await backend<ApiResponse<AdminExtensionDetail>>(
      id ? `admin/extensions/${type}/${id}` : `admin/extensions/${type}`,
      { method: id ? 'PUT' : 'POST', body: payload }
    )
    savedId = data.id
  } catch (error) {
    if (error instanceof BackendError && error.isValidation) {
      const fieldErrors: Record<string, string> = {}
      for (const [key, messages] of Object.entries(error.errors))
        fieldErrors[key.replace(/^settings\./, '')] = messages[0]
      return { ok: false, error: null, fieldErrors }
    }
    return { ok: false, error: await errorMessage(error), fieldErrors: {} }
  }

  revalidatePath(extensionPaths[type])
  if (type === 'other') revalidatePath('/', 'layout')
  const t = await getTranslations('admin.common')
  return { ok: true, id: savedId as number, message: t('saved') }
}

export async function extensionSchemaAction(
  type: ExtensionKind,
  extension: string,
  id: number | null,
  values: Record<string, ExtensionFieldValue>
): Promise<ActionResult<AdminExtensionField[]>> {
  try {
    const { data } = await backend<
      ApiResponse<{ fields: AdminExtensionField[] }>
    >(`admin/extensions/${type}/schema`, {
      method: 'POST',
      body: { extension, id, values },
    })
    return { ok: true, data: data.fields }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function testExtensionAction(
  type: ExtensionKind,
  id: number,
  settings: Record<string, ExtensionFieldValue>
): Promise<ActionResult<{ ok: boolean; message: string }>> {
  try {
    const { data } = await backend<
      ApiResponse<{ ok: boolean; message: string }>
    >(`admin/extensions/${type}/${id}/test`, {
      method: 'POST',
      body: { settings },
    })
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function installExtensionAction(
  extension: string
): Promise<ActionResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      'admin/extensions/other/install',
      { method: 'POST', body: { extension } }
    )
    revalidatePath('/admin/extensions')
    revalidatePath('/', 'layout')
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function deleteExtensionAction(
  type: ExtensionKind,
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/extensions/${type}/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath(extensionPaths[type])
  if (type === 'other') revalidatePath('/', 'layout')
  return { ok: true, data: null }
}

export async function saveRoleAction(
  id: number | null,
  payload: { name: string; permissions: string[] }
): Promise<
  | { ok: true; id: number; message: string }
  | { ok: false; error: string | null; fieldErrors: Record<string, string> }
> {
  let savedId = id
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      id ? `admin/roles/${id}` : 'admin/roles',
      { method: id ? 'PUT' : 'POST', body: payload }
    )
    savedId = data.id
  } catch (error) {
    if (error instanceof BackendError && error.isValidation) {
      const fieldErrors: Record<string, string> = {}
      for (const [key, messages] of Object.entries(error.errors))
        fieldErrors[key.startsWith('permissions') ? 'permissions' : key] =
          messages[0]
      return { ok: false, error: null, fieldErrors }
    }
    return { ok: false, error: await errorMessage(error), fieldErrors: {} }
  }

  revalidatePath('/admin/roles')
  const t = await getTranslations('admin.common')
  return { ok: true, id: savedId as number, message: t('saved') }
}

export async function deleteRoleAction(
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/roles/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }

  revalidatePath('/admin/roles')
  return { ok: true, data: null }
}

export async function saveSettingsAction(
  group: string,
  settings: Record<string, ExtensionFieldValue>
): Promise<
  | { ok: true; data: AdminSettings; message: string }
  | { ok: false; error: string | null; fieldErrors: Record<string, string> }
> {
  try {
    const { data } = await backend<ApiResponse<AdminSettings>>(
      `admin/settings/${group}`,
      { method: 'PUT', body: { settings } }
    )
    revalidatePath('/admin/settings')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    if (error instanceof BackendError && error.isValidation) {
      const fieldErrors: Record<string, string> = {}
      for (const [key, messages] of Object.entries(error.errors))
        fieldErrors[key.replace(/^settings\./, '')] = messages[0]
      return { ok: false, error: null, fieldErrors }
    }
    return { ok: false, error: await errorMessage(error), fieldErrors: {} }
  }
}

export async function sendTestEmailAction(
  recipient: string
): Promise<ActionResult<{ ok: boolean; message: string }>> {
  try {
    const { data } = await backend<
      ApiResponse<{ ok: boolean; message: string }>
    >('admin/settings/test-email', { method: 'POST', body: { recipient } })
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function retryJobAction(id: number): Promise<ActionResult<null>> {
  try {
    await backend(`admin/logs/failed-jobs/${id}/retry`, { method: 'POST' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/logs')
  return { ok: true, data: null }
}

export async function deleteJobAction(id: number): Promise<ActionResult<null>> {
  try {
    await backend(`admin/logs/failed-jobs/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/logs')
  return { ok: true, data: null }
}

export interface ProductPayload {
  name: string
  slug: string
  category_id: number | null
  description: string
  stock: number | null
  per_user_limit: number | null
  allow_quantity: string
  email_template: string
  hidden: boolean
  plans: AdminPlanInput[]
  upgrade_ids: number[]
  server_id: number | null
  settings: Record<string, ExtensionFieldValue>
}

export async function saveProductAction(
  id: number | null,
  payload: ProductPayload
): Promise<
  | { ok: true; data: AdminProductDetail; message: string }
  | { ok: false; error: string | null; fieldErrors: Record<string, string> }
> {
  try {
    const { data } = await backend<ApiResponse<AdminProductDetail>>(
      id ? `admin/products/${id}` : 'admin/products',
      { method: id ? 'PUT' : 'POST', body: payload }
    )
    revalidatePath('/admin/products')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    if (error instanceof BackendError && error.isValidation) {
      const fieldErrors: Record<string, string> = {}
      for (const [key, messages] of Object.entries(error.errors))
        fieldErrors[key] = messages[0]
      return { ok: false, error: null, fieldErrors }
    }
    return { ok: false, error: await errorMessage(error), fieldErrors: {} }
  }
}

export async function productSchemaAction(
  serverId: number,
  productId: number | null,
  values: Record<string, ExtensionFieldValue>
): Promise<ActionResult<AdminExtensionField[]>> {
  try {
    const { data } = await backend<
      ApiResponse<{ fields: AdminExtensionField[] }>
    >('admin/products/schema', {
      method: 'POST',
      body: { server_id: serverId, product_id: productId, values },
    })
    return { ok: true, data: data.fields }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function duplicateProductAction(
  id: number
): Promise<ActionResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<AdminProductDetail>>(
      `admin/products/${id}/duplicate`,
      { method: 'POST' }
    )
    revalidatePath('/admin/products')
    return { ok: true, data: { id: data.id } }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function deleteProductAction(
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/products/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/products')
  return { ok: true, data: null }
}

export async function saveCategoryAction(
  id: number | null,
  payload: {
    name: string
    slug: string
    description: string
    parent_id: number | null
    sort: number | null
  }
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      id ? `admin/categories/${id}` : 'admin/categories',
      { method: id ? 'PUT' : 'POST', body: payload }
    )
    revalidatePath('/admin/categories')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function deleteCategoryAction(
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/categories/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/categories')
  return { ok: true, data: null }
}

export async function uploadImageAction(
  target: 'categories' | 'products',
  id: number,
  formData: FormData
): Promise<ActionResult<{ image_url: string }>> {
  try {
    const { data } = await backend<ApiResponse<{ image_url: string }>>(
      `admin/${target}/${id}/image`,
      { method: 'POST', body: formData }
    )
    revalidatePath(`/admin/${target}`)
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}

export async function removeImageAction(
  target: 'categories' | 'products',
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/${target}/${id}/image`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath(`/admin/${target}`)
  return { ok: true, data: null }
}

export interface ConfigOptionPayload {
  name: string
  description: string
  env_variable: string
  type: string
  hidden: boolean
  upgradable: boolean
  product_ids: number[]
  children: {
    id?: number | null
    name: string
    env_variable: string
    plans: AdminPlanInput[]
  }[]
}

export async function saveConfigOptionAction(
  id: number | null,
  payload: ConfigOptionPayload
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      id ? `admin/config-options/${id}` : 'admin/config-options',
      { method: id ? 'PUT' : 'POST', body: payload }
    )
    revalidatePath('/admin/config-options')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}

export async function deleteConfigOptionAction(
  id: number
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/config-options/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath('/admin/config-options')
  return { ok: true, data: null }
}

export async function saveTemplateAction(
  id: number,
  payload: Record<string, unknown>
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      `admin/notification-templates/${id}`,
      { method: 'PUT', body: payload }
    )
    revalidatePath('/admin/templates')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}
