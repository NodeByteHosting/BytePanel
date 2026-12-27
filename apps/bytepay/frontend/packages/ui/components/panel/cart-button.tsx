'use client'

import Link from 'next/link'

import { ShoppingCart } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { Button } from '@/packages/ui/components/ui/button'

export function CartButton({ count }: { count: number }) {
  const t = useTranslations('cart')

  return (
    <Button asChild variant="ghost" size="icon" className="relative h-9 w-9 rounded-full">
      <Link href="/cart" aria-label={t('openCart', { count })}>
        <ShoppingCart className="size-[1.1rem]" />
        {count > 0 && (
          <span className="absolute -right-0.5 -top-0.5 flex min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-semibold leading-4 text-primary-foreground">
            {count > 99 ? '99+' : count}
          </span>
        )}
      </Link>
    </Button>
  )
}
