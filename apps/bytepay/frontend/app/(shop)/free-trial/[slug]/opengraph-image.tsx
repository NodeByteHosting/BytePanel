import { getFreeTrial } from '@/packages/core/lib/server/client-area'
import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte free trial'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

type Props = { params: Promise<{ slug: string }> }

export default async function Image({ params }: Props) {
  const { slug } = await params
  const [trial, t] = await Promise.all([
    getFreeTrial(slug).catch(() => null),
    getTranslations('freeTrial'),
  ])
  if (!trial) return ogCard({ eyebrow: t('tryIt'), title: t('bannerText') })

  const length = t(`duration.${trial.duration_unit}`, {
    count: trial.duration,
  })

  return ogCard({
    eyebrow: t('badge', { length }),
    title: trial.name,
    subtitle:
      trial.description ??
      t('of', { product: trial.product.name, plan: trial.plan.name }),
    chips: [t('point.noCard'), t('point.free', { length })],
  })
}
