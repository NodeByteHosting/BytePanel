'use client'

import Link from 'next/link'
import { usePathname } from 'next/navigation'

import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

const TABS = [
  { href: '/account', key: 'profile' },
  { href: '/account/security', key: 'security' },
  { href: '/account/credits', key: 'credits' },
  { href: '/account/payment-methods', key: 'paymentMethods' },
  { href: '/account/notifications', key: 'notifications' },
  { href: '/account/affiliate', key: 'affiliate' },
  { href: '/account/discord', key: 'discord' },
] as const

export function AccountTabs({
  discord = false,
  affiliate = false,
}: {
  discord?: boolean
  affiliate?: boolean
}) {
  const t = useTranslations('account.tabs')
  const pathname = usePathname()

  return (
    <nav className="-mb-px flex gap-1 overflow-x-auto border-b border-border/60">
      {TABS.filter(
        (tab) =>
          (discord || tab.key !== 'discord') &&
          (affiliate || tab.key !== 'affiliate')
      ).map((tab) => {
        const active = pathname === tab.href
        return (
          <Link
            key={tab.href}
            href={tab.href}
            aria-current={active ? 'page' : undefined}
            className={cn(
              'whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium transition-colors',
              active
                ? 'border-primary text-foreground'
                : 'border-transparent text-muted-foreground hover:border-border hover:text-foreground'
            )}
          >
            {t(tab.key)}
          </Link>
        )
      })}
    </nav>
  )
}
