import type { Metadata } from 'next'
import Link from 'next/link'

import { getPanelConfig } from '@/packages/core/lib/server/auth'
import { getFreeTrial } from '@/packages/core/lib/server/client-area'
import { FraudDeviceScript } from '@/packages/ui/components/fraud-device-script'
import { Button } from '@/packages/ui/components/ui/button'
import { CheckCircle2, Clock, Gift, TriangleAlert } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { StartTrialButton } from './start-trial-button'

type Props = { params: Promise<{ slug: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const trial = await getFreeTrial((await params).slug)
  return { title: trial.name }
}

export default async function FreeTrialPage({ params }: Props) {
  const { slug } = await params
  const [trial, t, config] = await Promise.all([
    getFreeTrial(slug),
    getTranslations('freeTrial'),
    getPanelConfig().catch(() => null),
  ])
  const here = `/free-trial/${trial.slug}`
  const length = t(`duration.${trial.duration_unit}`, { count: trial.duration })

  return (
    <div className="mx-auto max-w-2xl">
      <section className="relative overflow-hidden rounded-3xl border border-border/60 bg-card/60 p-6 sm:p-10">
        <div
          aria-hidden
          className="absolute inset-0 bg-linear-to-br from-primary/15 via-transparent to-emerald-500/10"
        />
        <div className="relative space-y-6">
          <span className="inline-flex items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-medium text-emerald-600 dark:text-emerald-400">
            <Gift className="size-3.5" />
            {t('badge', { length })}
          </span>
          <div className="space-y-2">
            <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">
              {trial.name}
            </h1>
            <p className="text-muted-foreground">
              {t('of', { product: trial.product.name, plan: trial.plan.name })}
            </p>
          </div>
          {trial.description && (
            <p className="whitespace-pre-line text-sm leading-relaxed">
              {trial.description}
            </p>
          )}
          <ul className="grid gap-2 text-sm">
            {[
              t('point.free', { length }),
              t('point.noCard'),
              trial.manual ? t('point.manual') : t('point.instant'),
            ].map((point) => (
              <li key={point} className="flex gap-2">
                <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-emerald-500" />
                {point}
              </li>
            ))}
          </ul>

          {trial.eligibility === null ? (
            <>
              <StartTrialButton slug={trial.slug} />
              <FraudDeviceScript
                enabled={config?.features?.fraud_device_check}
              />
            </>
          ) : trial.eligibility === 'login' ? (
            <div className="flex flex-col gap-3 sm:flex-row">
              <Button asChild size="lg" className="h-12 rounded-full px-8">
                <Link href={`/register?next=${encodeURIComponent(here)}`}>
                  {t('createAccount')}
                </Link>
              </Button>
              <Button
                asChild
                size="lg"
                variant="outline"
                className="h-12 rounded-full px-8"
              >
                <Link href={`/login?next=${encodeURIComponent(here)}`}>
                  {t('signIn')}
                </Link>
              </Button>
            </div>
          ) : (
            <div className="space-y-3">
              <p className="flex items-start gap-2 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm">
                <TriangleAlert className="mt-0.5 size-4 shrink-0 text-amber-500" />
                {t(`ineligible.${trial.eligibility}`)}
              </p>
              {trial.eligibility === 'verify_email' && (
                <Button asChild className="rounded-full">
                  <Link href="/verify-email">{t('verify')}</Link>
                </Button>
              )}
              {trial.product.category_slug && (
                <Button asChild variant="outline" className="rounded-full">
                  <Link
                    href={`/store/${trial.product.category_slug}/${trial.product.slug}`}
                  >
                    {t('buyInstead')}
                  </Link>
                </Button>
              )}
            </div>
          )}

          <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Clock className="size-3.5" />
            {t('expiryNote', { length })}
          </p>
        </div>
      </section>
    </div>
  )
}
