'use server'

import { revalidatePath } from 'next/cache'
import { cookies } from 'next/headers'
import { redirect } from 'next/navigation'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import { syncCartId } from '@/packages/core/lib/server/session'
import type {
  ApiResponse,
  CartData,
  CheckoutResult,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

type Result = { ok: true } | { ok: false; error: string; field?: string }

async function failure(error: unknown): Promise<Result> {
  if (error instanceof BackendError && error.isValidation) {
    const [field, messages] = Object.entries(error.errors)[0] ?? []
    return { ok: false, error: messages?.[0] ?? error.message, field }
  }
  if (error instanceof BackendError && error.status < 500)
    return { ok: false, error: error.message }
  return { ok: false, error: (await getTranslations('errors'))('unexpected') }
}

async function mutate(
  path: string,
  method: 'POST' | 'PATCH' | 'DELETE',
  body?: unknown
): Promise<Result> {
  try {
    const { data } = await backend<ApiResponse<CartData>>(path, {
      method,
      body,
      cart: true,
    })
    await syncCartId(data.cart_id)
  } catch (error) {
    return failure(error)
  }
  revalidatePath('/', 'layout')
  return { ok: true }
}

export async function updateQuantityAction(itemId: number, quantity: number) {
  return mutate(`cart/items/${itemId}`, 'PATCH', { quantity })
}

export async function removeItemAction(itemId: number) {
  return mutate(`cart/items/${itemId}`, 'DELETE')
}

export async function applyCouponAction(code: string) {
  return mutate('cart/coupon', 'POST', { code })
}

export async function removeCouponAction() {
  return mutate('cart/coupon', 'DELETE')
}

export async function checkoutAction(tosAccepted: boolean): Promise<Result> {
  let result: CheckoutResult
  try {
    const { data } = await backend<ApiResponse<CheckoutResult>>(
      'cart/checkout',
      {
        method: 'POST',
        cart: true,
        body: {
          tos: tosAccepted,
          flp_checksum: (await cookies()).get('flp_checksum')?.value,
        },
      }
    )
    result = data
  } catch (error) {
    if (error instanceof BackendError && error.isUnauthenticated)
      redirect('/login?next=/cart')
    if (error instanceof BackendError && error.code === 'email_unverified')
      redirect('/verify-email')
    return failure(error)
  }

  await syncCartId(null)
  revalidatePath('/', 'layout')

  if (result.invoice_id)
    redirect(
      `/invoices/${result.invoice_id}?pay=1${result.under_review ? '&review=1' : ''}`
    )
  redirect(
    result.service_ids.length === 1
      ? `/services/${result.service_ids[0]}`
      : '/services'
  )
}
