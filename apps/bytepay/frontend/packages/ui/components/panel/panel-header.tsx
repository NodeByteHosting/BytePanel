'use client'

import { NotificationBell } from '@/app/(panel)/notifications/notification-bell'
import { CartButton } from '@/packages/ui/components/panel/cart-button'
import { ThemeToggle } from '@/packages/ui/components/theme-toggle'
import { Separator } from '@/packages/ui/components/ui/separator'
import { SidebarTrigger } from '@/packages/ui/components/ui/sidebar'
import { useTranslations } from 'next-intl'

export function PanelHeader({ cartCount }: { cartCount: number }) {
  const t = useTranslations('nav')

  return (
    <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center gap-2 border-b border-border/60 bg-background/80 px-4 backdrop-blur-md">
      <SidebarTrigger className="-ml-1" aria-label={t('openMenu')} />
      <Separator orientation="vertical" className="mr-2 h-4!" />
      <div className="flex-1" />
      <NotificationBell />
      <CartButton count={cartCount} />
      <ThemeToggle />
    </header>
  )
}
