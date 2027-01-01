import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte announcements'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

export default async function Image() {
  const t = await getTranslations('announcements')
  return ogCard({
    eyebrow: t('badge'),
    title: t('title'),
    subtitle: t('subtitle'),
  })
}
