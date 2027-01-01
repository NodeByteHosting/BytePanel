import type React from 'react'

import Link from 'next/link'

import { Logo } from '@/packages/ui/components/logo'
import { ThemeToggle } from '@/packages/ui/components/theme-toggle'
import { ArrowLeft } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export default async function AuthLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const t = await getTranslations('auth')

  return (
    <div className="relative grid min-h-svh grid-cols-[minmax(0,1fr)] lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
      {/* Brand panel */}
      <aside className="relative hidden overflow-hidden border-r border-border/60 bg-card/40 lg:flex lg:flex-col lg:justify-between lg:p-12">
        <div className="absolute inset-0 bg-linear-to-br from-primary/15 via-background to-accent/10" />
        <div className="absolute inset-0 text-foreground/[0.03] bg-[linear-gradient(currentColor_1px,transparent_1px),linear-gradient(90deg,currentColor_1px,transparent_1px)] bg-size-[56px_56px] mask-[radial-gradient(ellipse_70%_60%_at_40%_40%,black_30%,transparent_100%)]" />

        <Link href="/" className="relative z-10 flex items-center gap-3">
          <Logo size={44} />
          <span className="flex flex-col">
            <span className="text-xl font-bold leading-tight">NodeByte</span>
            <span className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">
              {t('brandTagline')}
            </span>
          </span>
        </Link>

        <div className="relative z-10 flex justify-center">
          <Logo
            size={220}
            className="opacity-90 drop-shadow-[0_0_60px_color-mix(in_oklch,var(--primary)_35%,transparent)]"
          />
        </div>

        <a
          href="https://nodebyte.host"
          className="relative z-10 inline-flex w-fit items-center gap-2 text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          {t('backToSite')}
        </a>
      </aside>

      {/* Form */}
      <main className="relative flex min-w-0 flex-col overflow-x-clip">
        <div className="absolute inset-0 bg-linear-to-b from-primary/5 via-background to-background lg:hidden" />
        <header className="relative z-10 flex items-center justify-between p-4 sm:p-6">
          <Link href="/" className="flex items-center gap-2 lg:invisible">
            <Logo size={36} />
            <span className="text-lg font-bold">NodeByte</span>
          </Link>
          <ThemeToggle />
        </header>
        <div className="relative z-10 flex flex-1 items-center justify-center px-4 pb-16 sm:px-6">
          <div className="w-full max-w-md">{children}</div>
        </div>
      </main>
    </div>
  )
}
