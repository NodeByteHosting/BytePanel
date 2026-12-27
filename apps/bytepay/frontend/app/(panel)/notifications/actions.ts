'use server'

import { revalidatePath } from 'next/cache'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import type {
  ApiResponse,
  AppNotification,
  NotificationSummary,
  PushConfig,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

type Result<T> = { ok: true; data: T } | { ok: false; error: string }

async function failure(error: unknown): Promise<{ ok: false; error: string }> {
  const t = await getTranslations('errors')
  if (
    error instanceof BackendError &&
    !error.isUnauthenticated &&
    error.code !== 'unavailable'
  )
    return { ok: false, error: error.message }
  return { ok: false, error: t('unexpected') }
}

export async function notificationSummaryAction(): Promise<
  Result<NotificationSummary>
> {
  try {
    const { data } = await backend<ApiResponse<NotificationSummary>>(
      'notifications/summary'
    )
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

export async function markNotificationReadAction(
  id: number
): Promise<Result<AppNotification>> {
  try {
    const { data } = await backend<ApiResponse<AppNotification>>(
      `notifications/${id}/read`,
      { method: 'POST' }
    )
    revalidatePath('/notifications')
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

export async function markAllNotificationsReadAction(): Promise<Result<null>> {
  try {
    await backend('notifications/read-all', { method: 'POST' })
    revalidatePath('/notifications')
    return { ok: true, data: null }
  } catch (error) {
    return failure(error)
  }
}

export async function pushConfigAction(): Promise<Result<PushConfig>> {
  try {
    const { data } =
      await backend<ApiResponse<PushConfig>>('notifications/push')
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

export async function subscribePushAction(subscription: {
  endpoint: string
  keys: { p256dh: string; auth: string }
}): Promise<Result<{ test_sent: boolean; reason: string | null }>> {
  try {
    const { data } = await backend<
      ApiResponse<{ test_sent: boolean; reason: string | null }>
    >('notifications/push/subscriptions', {
      method: 'POST',
      body: subscription,
    })
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

export async function unsubscribePushAction(
  endpoint: string
): Promise<Result<null>> {
  try {
    await backend('notifications/push/subscriptions', {
      method: 'DELETE',
      body: { endpoint },
    })
    return { ok: true, data: null }
  } catch (error) {
    return failure(error)
  }
}
