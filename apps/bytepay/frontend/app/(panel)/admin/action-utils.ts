import { BackendError } from '@/packages/core/lib/server/backend'
import { getTranslations } from 'next-intl/server'
import 'server-only'

export type ActionResult<T> =
  { ok: true; data: T } | { ok: false; error: string }

export async function errorMessage(error: unknown): Promise<string> {
  const t = await getTranslations('errors')
  if (error instanceof BackendError && error.isValidation)
    return Object.values(error.errors)[0]?.[0] ?? error.message
  if (
    error instanceof BackendError &&
    !error.isUnauthenticated &&
    error.code !== 'unavailable'
  )
    return error.message
  return t('unexpected')
}

export type SaveResult<T> =
  | { ok: true; data: T; message: string }
  | { ok: false; error: string | null; fieldErrors: Record<string, string> }

export async function saveFailure(error: unknown): Promise<{
  ok: false
  error: string | null
  fieldErrors: Record<string, string>
}> {
  if (error instanceof BackendError && error.isValidation) {
    const fieldErrors: Record<string, string> = {}
    for (const [key, messages] of Object.entries(error.errors))
      fieldErrors[key] = messages[0]
    return { ok: false, error: null, fieldErrors }
  }
  return { ok: false, error: await errorMessage(error), fieldErrors: {} }
}
