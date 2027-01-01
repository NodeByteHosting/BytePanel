import { listStoreCategories } from '@/packages/core/lib/server/client-area'
import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte store'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

export default async function Image() {
  const [categories, t] = await Promise.all([
    listStoreCategories().catch(() => []),
    getTranslations('store'),
  ])
  return ogCard({
    eyebrow: t('title'),
    title: t('subtitle'),
    chips: categories.map((category) => category.name),
  })
}
