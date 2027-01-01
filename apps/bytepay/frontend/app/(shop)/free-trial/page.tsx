import type { Metadata } from 'next'
import { availableTrials } from '@/packages/core/lib/server/free-trials'
import { TrialCard } from '@/packages/ui/components/store/trial-card'
import { getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('freeTrial')
  return { title: t('title'), description: t('subtitle') }
}

export default async function FreeTrialsPage() {
  const [trials, t] = await Promise.all([
    availableTrials(),
    getTranslations('freeTrial'),
  ])

  return (
    <div className="mx-auto max-w-6xl space-y-8">
      <div className="space-y-2">
        <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">
          {t('title')}
        </h1>
        <p className="text-muted-foreground">{t('subtitle')}</p>
      </div>

      {trials.length > 0 ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {trials.map((trial) => (
            <TrialCard key={trial.slug} trial={trial} />
          ))}
        </div>
      ) : (
        <p className="rounded-2xl border border-border/60 bg-card/60 p-6 text-sm text-muted-foreground">
          {t('empty')}
        </p>
      )}
    </div>
  )
}
