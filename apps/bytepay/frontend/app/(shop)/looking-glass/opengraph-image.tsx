import { getLookingGlass } from '@/packages/core/lib/server/client-area'
import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte looking glass'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

export default async function Image() {
  const [locations, t] = await Promise.all([
    getLookingGlass().catch(() => []),
    getTranslations('lookingGlass'),
  ])
  return ogCard({
    eyebrow: t('badge'),
    title: t('title'),
    subtitle: t('subtitle'),
    chips: locations.map((location) => location.city ?? location.name),
  })
}
