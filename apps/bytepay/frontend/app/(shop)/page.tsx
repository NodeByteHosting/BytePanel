import type { Metadata } from 'next'
import Link from 'next/link'
import { redirect } from 'next/navigation'

import { getCurrentUser } from '@/packages/core/lib/server/auth'
import { listStoreCategories } from '@/packages/core/lib/server/client-area'
import { availableTrials } from '@/packages/core/lib/server/free-trials'
import { CategoryCard } from '@/packages/ui/components/store/category-card'
import { TrialCard } from '@/packages/ui/components/store/trial-card'
import { Button } from '@/packages/ui/components/ui/button'
import { ArrowRight, Globe, Layers, Shield, Sparkles, Zap } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('home')
  return {
    title: { absolute: `${t('title')} · ${t('headline')} ${t('highlight')}` },
  }
}

const STATS = [
  { key: 'uptime', icon: Shield, tone: 'bg-primary/10 text-primary' },
  { key: 'ping', icon: Zap, tone: 'bg-accent/10 text-accent' },
  { key: 'support', icon: Globe, tone: 'bg-primary/10 text-primary' },
] as const

export default async function HomePage() {
  if (await getCurrentUser()) redirect('/dashboard')

  const [categories, trials, t] = await Promise.all([
    listStoreCategories(),
    availableTrials(),
    getTranslations('home'),
  ])

  return (
    <div className="space-y-24 pb-12 sm:space-y-32">
      <section className="relative -mt-8 pb-6 pt-16 sm:pt-24">
        {/* Full-bleed background: wider than the page column, clipped by the guest shell */}
        <div
          aria-hidden
          className="pointer-events-none absolute inset-y-0 left-1/2 w-screen -translate-x-1/2"
        >
          <div className="absolute inset-0 bg-linear-to-b from-primary/5 via-background to-background" />
          <div
            className="absolute inset-0"
            style={{
              background:
                'radial-gradient(ellipse 60% 50% at 30% 20%, color-mix(in oklch, var(--primary) 14%, transparent) 0%, transparent 100%), radial-gradient(ellipse 50% 40% at 80% 60%, color-mix(in oklch, var(--accent) 12%, transparent) 0%, transparent 100%)',
            }}
          />
          <div className="absolute inset-0 bg-[linear-gradient(currentColor_1px,transparent_1px),linear-gradient(90deg,currentColor_1px,transparent_1px)] bg-size-[64px_64px] text-foreground/[0.03] mask-[radial-gradient(ellipse_60%_60%_at_50%_40%,black_40%,transparent_100%)]" />
        </div>

        <div className="relative mx-auto max-w-4xl space-y-8 text-center">
          <div className="inline-flex items-center gap-2 rounded-full border border-primary/20 bg-primary/10 px-4 py-2 text-sm backdrop-blur-sm">
            <Sparkles className="size-4 text-primary" />
            <span className="text-muted-foreground">{t('badge')}</span>
          </div>

          <div className="space-y-5">
            <h1 className="text-4xl font-bold tracking-tight sm:text-6xl lg:text-7xl">
              {t('headline')}
              <br />
              <span className="bg-linear-to-r from-primary via-primary to-accent bg-clip-text text-transparent">
                {t('highlight')}
              </span>
            </h1>
            <p className="mx-auto max-w-2xl text-lg leading-relaxed text-muted-foreground sm:text-xl">
              {t('subtitle')}
            </p>
          </div>

          <div className="flex flex-col items-center justify-center gap-3 sm:flex-row sm:gap-4">
            <Button
              asChild
              size="lg"
              className="h-12 w-full gap-2 rounded-full px-8 text-base sm:w-auto"
            >
              <Link href="/store">
                {t('browse')}
                <ArrowRight />
              </Link>
            </Button>
            <Button
              asChild
              size="lg"
              variant="outline"
              className="h-12 w-full rounded-full border-border/50 px-8 text-base sm:w-auto"
            >
              <Link href="/login">{t('signIn')}</Link>
            </Button>
          </div>

          <div className="grid grid-cols-1 gap-4 pt-6 text-left sm:grid-cols-3">
            {STATS.map(({ key, icon: Icon, tone }) => (
              <div
                key={key}
                className="rounded-2xl border border-border/50 bg-card/30 p-5 backdrop-blur-sm transition-all duration-300 hover:border-primary/30 hover:bg-card/50 hover:shadow-lg hover:shadow-primary/5"
              >
                <div
                  className={cn(
                    'mb-3 flex size-10 items-center justify-center rounded-xl',
                    tone
                  )}
                >
                  <Icon className="size-5" />
                </div>
                <div className="text-2xl font-bold tracking-tight sm:text-3xl">
                  {t(`stats.${key}.value`)}
                </div>
                <div className="mt-1 text-sm font-medium text-muted-foreground">
                  {t(`stats.${key}.label`)}
                </div>
                <p className="mt-2 text-xs leading-relaxed text-muted-foreground/70">
                  {t(`stats.${key}.text`)}
                </p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {categories.length > 0 && (
        <section className="space-y-12">
          <div className="space-y-4 text-center">
            <div className="inline-flex items-center gap-2 rounded-full border border-primary/20 bg-primary/10 px-4 py-1.5 text-sm text-primary">
              <Layers className="size-4" />
              <span>{t('services.badge')}</span>
            </div>
            <h2 className="text-3xl font-bold tracking-tight sm:text-4xl lg:text-5xl">
              {t('services.title')}{' '}
              <span className="bg-linear-to-r from-primary to-accent bg-clip-text text-transparent">
                {t('services.highlight')}
              </span>
            </h2>
            <p className="mx-auto max-w-2xl text-lg text-muted-foreground">
              {t('services.subtitle')}
            </p>
          </div>

          <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
            {categories.map((category) => (
              <CategoryCard
                key={category.id}
                category={category}
                cta={t('services.browse')}
              />
            ))}
          </div>
        </section>
      )}

      {trials.length > 0 && (
        <section className="space-y-8">
          <div className="space-y-3 text-center">
            <h2 className="text-3xl font-bold tracking-tight sm:text-4xl">
              {t('trials.title')}
            </h2>
            <p className="mx-auto max-w-2xl text-lg text-muted-foreground">
              {t('trials.subtitle')}
            </p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {trials.map((trial) => (
              <TrialCard key={trial.slug} trial={trial} />
            ))}
          </div>
        </section>
      )}

      <section className="relative overflow-hidden rounded-3xl border border-border/50 bg-card/30 px-6 py-12 text-center sm:px-12">
        <div className="absolute inset-0 bg-linear-to-br from-primary/10 via-transparent to-accent/10" />
        <div className="relative mx-auto max-w-xl space-y-4">
          <h2 className="text-2xl font-bold tracking-tight sm:text-3xl">
            {t('account.title')}
          </h2>
          <p className="text-muted-foreground">{t('account.text')}</p>
          <div className="flex flex-col items-center justify-center gap-3 pt-2 sm:flex-row">
            <Button asChild className="h-11 rounded-full px-7">
              <Link href="/login">{t('account.signIn')}</Link>
            </Button>
            <Button asChild variant="ghost" className="h-11 rounded-full px-7">
              <Link href="/register">{t('createAccount')}</Link>
            </Button>
          </div>
          <a
            href="https://nodebyte.host"
            className="inline-block pt-2 text-sm text-muted-foreground hover:text-foreground hover:underline"
          >
            {t('back')}
          </a>
        </div>
      </section>
    </div>
  )
}
