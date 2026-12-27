'use server'

import { revalidatePath } from 'next/cache'
import { redirect } from 'next/navigation'

import { BackendError, backend } from '@/packages/core/lib/server/backend'
import { syncCartId } from '@/packages/core/lib/server/session'
import type {
  ApiResponse,
  CartData,
  ConfigurePreview,
} from '@/packages/core/types/api'
import { getTranslations } from 'next-intl/server'

export interface ProductSelection {
  planId: number
  configOptions: Record<string, string | number | boolean | null>
  checkoutConfig: Record<string, string | null>
}

type Failure = {
  ok: false
  error?: string
  fieldErrors?: Record<string, string>
}

async function failure(error: unknown): Promise<Failure> {
  if (error instanceof BackendError && error.isValidation) {
    return {
      ok: false,
      fieldErrors: Object.fromEntries(
        Object.entries(error.errors).map(([key, messages]) => [
          key,
          messages[0],
        ])
      ),
    }
  }
  const t = await getTranslations('errors')
  if (error instanceof BackendError && error.status < 500)
    return { ok: false, error: error.message }
  return { ok: false, error: t('unexpected') }
}

export async function previewProductAction(
  category: string,
  product: string,
  selection: ProductSelection
): Promise<{ ok: true; data: ConfigurePreview } | Failure> {
  try {
    const { data } = await backend<ApiResponse<ConfigurePreview>>(
      `store/products/${encodeURIComponent(category)}/${encodeURIComponent(product)}/configure`,
      {
        method: 'POST',
        cart: true,
        body: {
          plan_id: selection.planId,
          config_options: selection.configOptions,
          checkout_config: selection.checkoutConfig,
        },
      }
    )
    return { ok: true, data }
  } catch (error) {
    return failure(error)
  }
}

export async function addToCartAction(
  productId: number,
  selection: ProductSelection,
  itemId?: number
): Promise<Failure> {
  try {
    const { data } = await backend<ApiResponse<CartData>>('cart/items', {
      method: 'POST',
      cart: true,
      body: {
        product_id: productId,
        item_id: itemId ?? null,
        plan_id: selection.planId,
        config_options: selection.configOptions,
        checkout_config: selection.checkoutConfig,
      },
    })
    await syncCartId(data.cart_id)
  } catch (error) {
    return failure(error)
  }

  revalidatePath('/', 'layout')
  redirect('/cart')
}
