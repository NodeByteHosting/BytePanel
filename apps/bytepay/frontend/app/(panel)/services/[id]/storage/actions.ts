'use server'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import { getTranslations } from 'next-intl/server'

const OPERATIONS = {
  overview: ['GET', ''],
  files: ['GET', 'files'],
  folders: ['POST', 'folders'],
  delete: ['POST', 'delete'],
  zipCheck: ['POST', 'zip'],
  move: ['POST', 'move'],
  share: ['POST', 'share'],
  downloadLink: ['GET', 'download-link'],
  uploadStart: ['POST', 'uploads'],
  uploadComplete: ['POST', 'uploads/complete'],
  uploadAbort: ['POST', 'uploads/abort'],
  versions: ['GET', 'versions'],
  versionRestore: ['POST', 'versions/restore'],
  versionDelete: ['POST', 'versions/delete'],
  deleted: ['GET', 'deleted'],
  undelete: ['POST', 'deleted/restore'],
  keyCreate: ['POST', 'keys'],
  settings: ['GET', 'settings'],
  versioning: ['PUT', 'settings/versioning'],
  public: ['PUT', 'settings/public'],
  lifecycle: ['PUT', 'settings/lifecycle'],
  cors: ['PUT', 'settings/cors'],
  revokeShares: ['POST', 'settings/revoke-shares'],
} as const

export type StorageOperation = keyof typeof OPERATIONS

export type StorageResult<T> =
  { ok: true; data: T } | { ok: false; error: string }

type Payload = Record<string, unknown>

async function failure(error: unknown): Promise<{ ok: false; error: string }> {
  if (error instanceof BackendError && error.code !== 'unavailable')
    return {
      ok: false,
      error: Object.values(error.errors)[0]?.[0] ?? error.message,
    }
  const t = await getTranslations('errors')
  return { ok: false, error: t('unexpected') }
}

async function call<T>(
  serviceId: number,
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  path: string,
  payload: Payload
): Promise<StorageResult<T>> {
  if (!Number.isInteger(serviceId) || serviceId < 1)
    return { ok: false, error: 'Invalid service.' }
  try {
    const data = await backend<T>(
      `services/${serviceId}/storage${path ? `/${path}` : ''}`,
      method === 'GET'
        ? {
            query: Object.fromEntries(
              Object.entries(payload).map(([key, value]) => [
                key,
                value == null ? undefined : String(value),
              ])
            ),
          }
        : { method, body: payload, timeoutMs: 60_000 }
    )
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

export async function storageAction<T>(
  serviceId: number,
  operation: StorageOperation,
  payload: Payload = {}
): Promise<StorageResult<T>> {
  const [method, path] = OPERATIONS[operation]
  return call<T>(serviceId, method, path, payload)
}

export async function updateKeyAction(
  serviceId: number,
  accessKey: string,
  payload: { name?: string; enabled?: boolean }
): Promise<StorageResult<{ ok: true }>> {
  return call(
    serviceId,
    'PATCH',
    `keys/${encodeURIComponent(accessKey)}`,
    payload
  )
}

export async function deleteKeyAction(
  serviceId: number,
  accessKey: string
): Promise<StorageResult<{ ok: true }>> {
  return call(serviceId, 'DELETE', `keys/${encodeURIComponent(accessKey)}`, {})
}
