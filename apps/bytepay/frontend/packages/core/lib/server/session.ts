import { cookies } from 'next/headers'

import 'server-only'

import {
  CART_COOKIE_DEV,
  CART_COOKIE_SECURE,
  OAUTH_COOKIE_DEV,
  OAUTH_COOKIE_SECURE,
  SESSION_COOKIE_DEV,
  SESSION_COOKIE_SECURE,
  TWO_FACTOR_COOKIE_DEV,
  TWO_FACTOR_COOKIE_SECURE,
} from '../session-cookies'
import { getRequestContext } from './request-context'

async function names() {
  const { secure } = await getRequestContext()
  return {
    secure,
    session: secure ? SESSION_COOKIE_SECURE : SESSION_COOKIE_DEV,
    twoFactor: secure ? TWO_FACTOR_COOKIE_SECURE : TWO_FACTOR_COOKIE_DEV,
    cart: secure ? CART_COOKIE_SECURE : CART_COOKIE_DEV,
    oauth: secure ? OAUTH_COOKIE_SECURE : OAUTH_COOKIE_DEV,
  }
}

export async function getSessionToken(): Promise<string | null> {
  const { session } = await names()
  return (await cookies()).get(session)?.value ?? null
}

export async function setSessionToken(token: string, expiresAt: string | null) {
  const { session, secure } = await names()
  ;(await cookies()).set(session, token, {
    httpOnly: true,
    secure,
    sameSite: 'lax',
    path: '/',
    ...(expiresAt ? { expires: new Date(expiresAt) } : {}),
  })
}

async function expireCookie(name: string, secure: boolean) {
  ;(await cookies()).set(name, '', {
    httpOnly: true,
    secure,
    sameSite: 'lax',
    path: '/',
    maxAge: 0,
  })
}

export async function clearSessionToken() {
  const { session, secure } = await names()
  await expireCookie(session, secure)
}

export interface TwoFactorChallenge {
  challenge: string
  next: string | null
}

export async function setTwoFactorChallenge(
  value: TwoFactorChallenge,
  maxAgeSeconds: number
) {
  const { twoFactor, secure } = await names()
  ;(await cookies()).set(twoFactor, JSON.stringify(value), {
    httpOnly: true,
    secure,
    sameSite: 'lax',
    path: '/',
    maxAge: maxAgeSeconds,
  })
}

export async function getTwoFactorChallenge(): Promise<TwoFactorChallenge | null> {
  const { twoFactor } = await names()
  const raw = (await cookies()).get(twoFactor)?.value
  if (!raw) return null
  try {
    return JSON.parse(raw) as TwoFactorChallenge
  } catch {
    return null
  }
}

export async function clearTwoFactorChallenge() {
  const { twoFactor, secure } = await names()
  await expireCookie(twoFactor, secure)
}

const CART_MAX_AGE = 60 * 60 * 24 * 30

export async function getCartId(): Promise<string | null> {
  const { cart } = await names()
  return (await cookies()).get(cart)?.value ?? null
}

export async function syncCartId(cartId: string | null) {
  const { cart, secure } = await names()
  if (cartId === (await getCartId())) return
  if (!cartId) return expireCookie(cart, secure)
  ;(await cookies()).set(cart, cartId, {
    httpOnly: true,
    secure,
    sameSite: 'lax',
    path: '/',
    maxAge: CART_MAX_AGE,
  })
}

export interface OAuthPending {
  state: string
  provider: string
  next: string | null
}

const OAUTH_MAX_AGE = 60 * 10

export async function setOAuthPending(value: OAuthPending) {
  const { oauth, secure } = await names()
  ;(await cookies()).set(oauth, JSON.stringify(value), {
    httpOnly: true,
    secure,
    sameSite: 'lax',
    path: '/',
    maxAge: OAUTH_MAX_AGE,
  })
}

export async function takeOAuthPending(): Promise<OAuthPending | null> {
  const { oauth, secure } = await names()
  const raw = (await cookies()).get(oauth)?.value
  if (!raw) return null
  await expireCookie(oauth, secure)
  try {
    return JSON.parse(raw) as OAuthPending
  } catch {
    return null
  }
}
