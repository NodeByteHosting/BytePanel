'use server'

import { revalidatePath } from 'next/cache'
import { redirect } from 'next/navigation'

import { getTranslations } from 'next-intl/server'

import type { FormState } from '@/packages/core/lib/form-state'
import { getPanelConfig, safeNext } from '@/packages/core/lib/server/auth'
import { field, toFormState } from '@/packages/core/lib/server/form-errors'
import { backend } from '@/packages/core/lib/server/backend'
import {
  clearSessionToken,
  clearTwoFactorChallenge,
  getTwoFactorChallenge,
  setSessionToken,
  setTwoFactorChallenge,
} from '@/packages/core/lib/server/session'
import type { ApiMessage, ApiResponse, LoginResult, SessionIssued } from '@/packages/core/types/api'

const DEFAULT_REDIRECT = '/dashboard'

async function startSession(session: SessionIssued) {
  await setSessionToken(session.token, session.expires_at)
  revalidatePath('/', 'layout')
}

export async function loginAction(_: FormState, formData: FormData): Promise<FormState> {
  const email = field(formData, 'email')
  const next = safeNext(field(formData, 'next'))
  let result: LoginResult

  try {
    const response = await backend<ApiResponse<LoginResult>>('auth/login', {
      method: 'POST',
      token: false,
      body: {
        email,
        password: field(formData, 'password'),
        remember: formData.get('remember') === 'on',
        captcha: field(formData, 'captcha') || null,
      },
    })
    result = response.data
  } catch (error) {
    return toFormState(error, { email })
  }

  if ('two_factor_required' in result) {
    await setTwoFactorChallenge({ challenge: result.challenge, next }, result.expires_in)
    redirect('/two-factor')
  }

  await startSession(result)
  redirect(next ?? DEFAULT_REDIRECT)
}

export async function twoFactorAction(_: FormState, formData: FormData): Promise<FormState> {
  const pending = await getTwoFactorChallenge()
  if (!pending) redirect('/login')

  let session: SessionIssued
  try {
    const response = await backend<ApiResponse<SessionIssued>>('auth/two-factor', {
      method: 'POST',
      token: false,
      body: { challenge: pending.challenge, code: field(formData, 'code') },
    })
    session = response.data
  } catch (error) {
    const state = await toFormState(error)
    if (state.error && !state.fieldErrors) {
      await clearTwoFactorChallenge()
    }
    return state
  }

  await clearTwoFactorChallenge()
  await startSession(session)
  redirect(safeNext(pending.next) ?? DEFAULT_REDIRECT)
}

export async function registerAction(_: FormState, formData: FormData): Promise<FormState> {
  const values = {
    first_name: field(formData, 'first_name'),
    last_name: field(formData, 'last_name'),
    email: field(formData, 'email'),
  }

  const properties: Record<string, string> = {}
  for (const [name, value] of formData.entries()) {
    const match = /^properties\[(.+)\]$/.exec(name)
    if (match && typeof value === 'string') properties[match[1]] = value
  }

  let session: SessionIssued
  try {
    const response = await backend<ApiResponse<SessionIssued>>('auth/register', {
      method: 'POST',
      token: false,
      body: {
        ...values,
        password: field(formData, 'password'),
        password_confirmation: field(formData, 'password_confirmation'),
        tos: formData.get('tos') === 'on',
        captcha: field(formData, 'captcha') || null,
        properties,
      },
    })
    session = response.data
  } catch (error) {
    return toFormState(error, { ...values, ...Object.fromEntries(Object.entries(properties).map(([k, v]) => [`properties[${k}]`, v])) })
  }

  await startSession(session)

  const config = await getPanelConfig()
  redirect(config.email_verification_required && !session.user.email_verified ? '/verify-email' : (safeNext(field(formData, 'next')) ?? DEFAULT_REDIRECT))
}

export async function forgotPasswordAction(_: FormState, formData: FormData): Promise<FormState> {
  const email = field(formData, 'email')
  try {
    await backend<ApiMessage>('auth/password/forgot', {
      method: 'POST',
      token: false,
      body: { email, captcha: field(formData, 'captcha') || null },
    })
  } catch (error) {
    return toFormState(error, { email })
  }

  const t = await getTranslations('auth.forgot')
  return { success: t('sent') }
}

export async function resetPasswordAction(_: FormState, formData: FormData): Promise<FormState> {
  try {
    await backend<ApiMessage>('auth/password/reset', {
      method: 'POST',
      token: false,
      body: {
        token: field(formData, 'token'),
        email: field(formData, 'email'),
        password: field(formData, 'password'),
        password_confirmation: field(formData, 'password_confirmation'),
        captcha: field(formData, 'captcha') || null,
      },
    })
  } catch (error) {
    return toFormState(error)
  }

  await clearSessionToken()
  redirect('/login?reset=1')
}

export async function resendVerificationAction(_: FormState, formData: FormData): Promise<FormState> {
  try {
    await backend<ApiMessage>('auth/email/resend', {
      method: 'POST',
      body: { captcha: field(formData, 'captcha') || null },
    })
  } catch (error) {
    return toFormState(error)
  }

  const t = await getTranslations('auth.verify')
  return { success: t('resent') }
}

export async function logoutAction() {
  try {
    await backend('auth/logout', { method: 'POST' })
  } catch {
  }
  await clearSessionToken()
  revalidatePath('/', 'layout')
  redirect('/login')
}
