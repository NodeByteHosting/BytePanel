import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte Hosting'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

export default async function Image() {
  const t = await getTranslations('home')
  return ogCard({
    eyebrow: t('badge'),
    title: `${t('headline')} ${t('highlight')}`,
    subtitle: t('subtitle'),
    chips: ['Game servers', 'VPS', 'DDoS protection', '24/7 support'],
  })
}
