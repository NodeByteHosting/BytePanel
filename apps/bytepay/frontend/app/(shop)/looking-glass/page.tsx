import type { Metadata } from 'next'

import { getLookingGlass } from '@/packages/core/lib/server/client-area'
import { ContentHero } from '@/packages/ui/components/content/content-hero'
import { Radar } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { LatencyGrid } from './latency-grid'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('lookingGlass')
  return { title: t('title'), description: t('subtitle') }
}

export default async function LookingGlassPage() {
  const [locations, t] = await Promise.all([
    getLookingGlass(),
    getTranslations('lookingGlass'),
  ])

  return (
    <div className="mx-auto max-w-5xl space-y-8">
      <ContentHero
        icon={Radar}
        badge={t('badge')}
        title={t('title')}
        subtitle={t('subtitle')}
      />
      <LatencyGrid locations={locations} />
      <p className="text-center text-xs text-muted-foreground">
        {t('disclaimer')}
      </p>
    </div>
  )
}
