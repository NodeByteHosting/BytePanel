import Link from 'next/link'

import type { FreeTrial } from '@/packages/core/types/api'
import { ArrowRight, Gift } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export async function TrialCard({ trial }: { trial: FreeTrial }) {
  const t = await getTranslations('freeTrial')
  const length = t(`duration.${trial.duration_unit}`, { count: trial.duration })

  return (
    <Link
      href={`/free-trial/${trial.slug}`}
      className="group relative flex flex-col overflow-hidden rounded-2xl border border-emerald-500/30 bg-card/60 p-5 transition-colors hover:border-emerald-500/60"
    >
      <div
        aria-hidden
        className="absolute inset-0 bg-linear-to-br from-emerald-500/10 via-transparent to-primary/10"
      />
      <span className="relative inline-flex w-fit items-center gap-1.5 rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-xs font-medium text-emerald-600 dark:text-emerald-400">
        <Gift className="size-3.5" />
        {t('badge', { length })}
      </span>
      <p className="relative mt-3 font-semibold group-hover:text-primary">
        {trial.name}
      </p>
      <p className="relative text-sm text-muted-foreground">
        {trial.product.name}
      </p>
      <span className="relative mt-4 inline-flex items-center gap-1 text-sm font-medium text-primary">
        {trial.in_stock ? t('tryIt') : t('soldOut')}
        <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" />
      </span>
    </Link>
  )
}

export async function TrialBanner({ trial }: { trial: FreeTrial }) {
  const t = await getTranslations('freeTrial')
  const length = t(`duration.${trial.duration_unit}`, { count: trial.duration })

  return (
    <Link
      href={`/free-trial/${trial.slug}`}
      className="group flex items-center gap-4 rounded-2xl border border-emerald-500/30 bg-emerald-500/5 p-4 transition-colors hover:border-emerald-500/60"
    >
      <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-600 dark:text-emerald-400">
        <Gift className="size-5" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="font-medium">{t('bannerTitle', { length })}</p>
        <p className="text-sm text-muted-foreground">{t('bannerText')}</p>
      </div>
      <ArrowRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
    </Link>
  )
}
