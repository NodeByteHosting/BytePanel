import { getTranslations } from 'next-intl/server'
import 'server-only'

import type { FormState } from '../form-state'
import { BackendError } from './backend'

const CODE_MESSAGES: Record<string, string> = {
  unavailable: 'errors.unavailable',
  challenge_expired: 'errors.challengeExpired',
  registration_disabled: 'errors.registrationDisabled',
}

export async function toFormState(
  error: unknown,
  values?: Record<string, string>
): Promise<FormState> {
  const t = await getTranslations()

  if (error instanceof BackendError) {
    if (error.isValidation) {
      const fieldErrors: Record<string, string> = {}
      for (const [key, messages] of Object.entries(error.errors)) {
        const name = key.replace(/^properties\.(.+)$/, 'properties[$1]')
        fieldErrors[name] = messages[0]
      }
      return { fieldErrors, values }
    }

    const key = error.code ? CODE_MESSAGES[error.code] : undefined
    return {
      error: key
        ? t(key)
        : error.status >= 500
          ? t('errors.unexpected')
          : error.message,
      values,
    }
  }

  console.error('[form] unexpected error', error)
  return { error: t('errors.unexpected'), values }
}

export function field(formData: FormData, name: string): string {
  const value = formData.get(name)
  return typeof value === 'string' ? value : ''
}
