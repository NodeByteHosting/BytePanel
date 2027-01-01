'use server'

import { revalidatePath } from 'next/cache'

import { backend } from '@/packages/core/lib/server/backend'
import type { ApiResponse } from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

import {
  type ActionResult,
  type SaveResult,
  errorMessage,
  saveFailure,
} from './action-utils'

async function save(
  path: string,
  id: number | null,
  body: Record<string, unknown>,
  revalidate: string
): Promise<SaveResult<{ id: number }>> {
  try {
    const { data } = await backend<ApiResponse<{ id: number }>>(
      id ? `admin/${path}/${id}` : `admin/${path}`,
      { method: id ? 'PUT' : 'POST', body }
    )
    revalidatePath(revalidate, 'layout')
    const t = await getTranslations('admin.common')
    return { ok: true, data, message: t('saved') }
  } catch (error) {
    return saveFailure(error)
  }
}

async function destroy(
  path: string,
  id: number,
  revalidate: string
): Promise<ActionResult<null>> {
  try {
    await backend(`admin/${path}/${id}`, { method: 'DELETE' })
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
  revalidatePath(revalidate, 'layout')
  return { ok: true, data: null }
}

export interface KbCategoryPayload {
  name: string
  slug: string
  description: string
  parent_id: number | null
  sort_order: number | null
  is_active: boolean
}

export async function saveKbCategoryAction(
  id: number | null,
  payload: KbCategoryPayload
) {
  return save(
    'knowledgebase/categories',
    id,
    { ...payload },
    '/admin/knowledgebase'
  )
}

export async function deleteKbCategoryAction(id: number) {
  return destroy('knowledgebase/categories', id, '/admin/knowledgebase')
}

export interface KbArticlePayload {
  category_id: number | null
  title: string
  slug: string
  summary: string
  content: string
  is_active: boolean
  sort_order: number | null
  published_at: string | null
}

export async function saveKbArticleAction(
  id: number | null,
  payload: KbArticlePayload
) {
  return save(
    'knowledgebase/articles',
    id,
    { ...payload },
    '/admin/knowledgebase'
  )
}

export async function deleteKbArticleAction(id: number) {
  return destroy('knowledgebase/articles', id, '/admin/knowledgebase')
}

export interface AnnouncementPayload {
  title: string
  slug: string
  description: string
  content: string
  is_active: boolean
  published_at: string
}

export async function saveAnnouncementAction(
  id: number | null,
  payload: AnnouncementPayload
) {
  return save('announcements', id, { ...payload }, '/admin/announcements')
}

export async function deleteAnnouncementAction(id: number) {
  return destroy('announcements', id, '/admin/announcements')
}

export interface FreeTrialPayload {
  name: string
  slug: string
  description: string
  product_id: number | null
  plan_id: number | null
  duration: number
  duration_unit: string
  limit_per_user: number
  stock: number | null
  enabled: boolean
  show_to_guests: boolean
  activation_method: string
  sort: number | null
}

export async function saveFreeTrialAction(
  id: number | null,
  payload: FreeTrialPayload
) {
  return save('free-trials', id, { ...payload }, '/admin/free-trials')
}

export async function deleteFreeTrialAction(id: number) {
  return destroy('free-trials', id, '/admin/free-trials')
}

export interface AffiliatePayload {
  user_email?: string
  code: string
  reward: number | null
  enabled: boolean
}

export async function saveAffiliateAction(
  id: number | null,
  payload: AffiliatePayload
) {
  return save('affiliates', id, { ...payload }, '/admin/affiliates')
}

export async function deleteAffiliateAction(id: number) {
  return destroy('affiliates', id, '/admin/affiliates')
}

export async function previewContentAction(
  content: string
): Promise<ActionResult<{ html: string; format: 'html' | 'markdown' }>> {
  try {
    const { data } = await backend<
      ApiResponse<{ html: string; format: 'html' | 'markdown' }>
    >('admin/content/preview', { method: 'POST', body: { content } })
    return { ok: true, data }
  } catch (error) {
    return { ok: false, error: await errorMessage(error) }
  }
}
