import type { Metadata } from 'next'
import Link from 'next/link'

import { getCurrentUser, getPanelConfig } from '@/packages/core/lib/server/auth'
import { getCart } from '@/packages/core/lib/server/client-area'
import { FraudDeviceScript } from '@/packages/ui/components/fraud-device-script'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { ShoppingCart } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { CartView } from './cart-view'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('cart')
  return { title: t('title') }
}

export default async function CartPage() {
  const [cart, user, t, config] = await Promise.all([
    getCart(),
    getCurrentUser(),
    getTranslations('cart'),
    getPanelConfig().catch(() => null),
  ])

  return (
    <div className="mx-auto max-w-6xl space-y-8">
      <PageHeader title={t('title')} />
      {cart.items.length === 0 ? (
        <EmptyState
          icon={ShoppingCart}
          title={t('empty')}
          action={
            <Button asChild className="rounded-full">
              <Link href="/store">{t('browse')}</Link>
            </Button>
          }
        />
      ) : (
        <>
          <CartView cart={cart} signedIn={!!user} />
          <FraudDeviceScript enabled={config?.features?.fraud_device_check} />
        </>
      )}
    </div>
  )
}
