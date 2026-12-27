import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte help center'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

export default async function Image() {
  const t = await getTranslations('help')
  return ogCard({
    eyebrow: t('badge'),
    title: t('title'),
    subtitle: t('subtitle'),
  })
}
