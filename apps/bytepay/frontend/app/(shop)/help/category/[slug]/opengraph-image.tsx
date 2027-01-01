import { getKbCategory } from '@/packages/core/lib/server/client-area'
import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte help topic'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

type Props = { params: Promise<{ slug: string }> }

export default async function Image({ params }: Props) {
  const { slug } = await params
  const [category, t] = await Promise.all([
    getKbCategory(slug).catch(() => null),
    getTranslations('help'),
  ])
  if (!category)
    return ogCard({
      eyebrow: t('badge'),
      title: t('title'),
      subtitle: t('subtitle'),
    })

  return ogCard({
    eyebrow: t('title'),
    title: category.name,
    subtitle: category.description ?? t('subtitle'),
    chips: [t('articlesCount', { count: category.articles_count })],
  })
}
