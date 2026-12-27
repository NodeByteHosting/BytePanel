import type React from 'react'

import { cookies } from 'next/headers'
import Link from 'next/link'

import { getPanelConfig } from '@/packages/core/lib/server/auth'
import { getCart } from '@/packages/core/lib/server/client-area'
import { getCartId } from '@/packages/core/lib/server/session'
import type { User } from '@/packages/core/types/api'
import { Logo } from '@/packages/ui/components/logo'
import { AppSidebar } from '@/packages/ui/components/panel/app-sidebar'
import { CartButton } from '@/packages/ui/components/panel/cart-button'
import { GuestMenu } from '@/packages/ui/components/panel/guest-menu'
import { PanelHeader } from '@/packages/ui/components/panel/panel-header'
import { ThemeToggle } from '@/packages/ui/components/theme-toggle'
import { Button } from '@/packages/ui/components/ui/button'
import {
  SidebarInset,
  SidebarProvider,
} from '@/packages/ui/components/ui/sidebar'
import { getTranslations } from 'next-intl/server'

async function features() {
  try {
    return (await getPanelConfig()).features ?? null
  } catch {
    return null
  }
}

async function cartCount(): Promise<number> {
  if (!(await getCartId())) return 0
  try {
    return (await getCart()).items.reduce((sum, item) => sum + item.quantity, 0)
  } catch {
    return 0
  }
}

export async function PanelShell({
  user,
  children,
}: {
  user: User | null
  children: React.ReactNode
}) {
  const [count, enabled] = await Promise.all([cartCount(), features()])

  if (!user) {
    const t = await getTranslations()
    const links = [
      { href: '/store', label: t('nav.store'), show: true },
      { href: '/help', label: t('nav.help'), show: enabled?.knowledgebase },
      {
        href: '/announcements',
        label: t('nav.announcements'),
        show: enabled?.announcements,
      },
      {
        href: '/looking-glass',
        label: t('nav.lookingGlass'),
        show: enabled?.looking_glass,
      },
    ]
      .filter((item) => item.show)
      .map(({ href, label }) => ({ href, label }))
    return (
      <div className="flex min-h-svh flex-col overflow-x-clip">
        <header className="sticky top-0 z-20 border-b border-border/60 bg-background/80 backdrop-blur-md">
          <div className="mx-auto flex h-16 max-w-6xl items-center gap-3 px-4 sm:px-6">
            <Link href="/" className="flex shrink-0 items-center gap-2.5">
              <Logo size={34} />
              <span className="flex flex-col leading-tight">
                <span className="font-bold">NodeByte</span>
                <span className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">
                  {t('nav.store')}
                </span>
              </span>
            </Link>
            <nav className="ml-4 hidden items-center gap-5 sm:flex">
              {links.map((item) => (
                <Link
                  key={item.href}
                  href={item.href}
                  className="text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
                >
                  {item.label}
                </Link>
              ))}
            </nav>
            <div className="flex-1" />
            <div className="flex shrink-0 items-center gap-1 sm:gap-2">
              <CartButton count={count} />
              <ThemeToggle />
              <Button
                asChild
                variant="ghost"
                className="rounded-full px-3 sm:px-4"
              >
                <Link href="/login?next=/store">{t('auth.login.submit')}</Link>
              </Button>
              <Button asChild className="hidden rounded-full sm:inline-flex">
                <Link href="/register?next=/store">
                  {t('cart.createAccount')}
                </Link>
              </Button>
              <GuestMenu
                links={links}
                register={{
                  href: '/register?next=/store',
                  label: t('cart.createAccount'),
                }}
                label={t('nav.openMenu')}
              />
            </div>
          </div>
        </header>
        <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8 sm:px-6">
          {children}
        </main>
      </div>
    )
  }

  const sidebarOpen = (await cookies()).get('sidebar_state')?.value !== 'false'

  return (
    <SidebarProvider defaultOpen={sidebarOpen}>
      <AppSidebar user={user} features={enabled} />
      <SidebarInset>
        <PanelHeader cartCount={count} />
        <div className="flex-1 px-4 py-6 sm:px-6 lg:px-8">{children}</div>
      </SidebarInset>
    </SidebarProvider>
  )
}
