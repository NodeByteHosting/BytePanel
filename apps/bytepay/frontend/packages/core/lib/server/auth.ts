import { cache } from 'react'

import { headers } from 'next/headers'
import { redirect } from 'next/navigation'

import type { ApiResponse, PanelConfig, User } from '@/packages/core/types/api'
import 'server-only'

import { PATHNAME_HEADER } from '../session-cookies'
import { BackendError, backend } from './backend'
import { getSessionToken } from './session'

export const getPanelConfig = cache(async (): Promise<PanelConfig> => {
  const { data } = await backend<ApiResponse<PanelConfig>>('config', {
    token: false,
  })
  return data
})

export const getCurrentUser = cache(async (): Promise<User | null> => {
  if (!(await getSessionToken())) return null

  try {
    const { data } = await backend<ApiResponse<User>>('me')
    return data
  } catch (error) {
    if (error instanceof BackendError && error.isUnauthenticated) return null
    throw error
  }
})

export function safeNext(next: string | null | undefined): string | null {
  if (
    !next ||
    !next.startsWith('/') ||
    next.startsWith('//') ||
    next.startsWith('/\\')
  )
    return null
  return next
}

export async function requireUser(): Promise<User> {
  const user = await getCurrentUser()
  if (user) return user

  const current = safeNext((await headers()).get(PATHNAME_HEADER))
  redirect(
    `/auth/expired${current ? `?next=${encodeURIComponent(current)}` : ''}`
  )
}
