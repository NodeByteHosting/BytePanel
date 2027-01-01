import { getKbArticle } from '@/packages/core/lib/server/client-area'
import { ogCard } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte help article'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

type Props = { params: Promise<{ slug: string }> }

export default async function Image({ params }: Props) {
  const { slug } = await params
  const [article, t] = await Promise.all([
    getKbArticle(slug).catch(() => null),
    getTranslations('help'),
  ])
  if (!article)
    return ogCard({
      eyebrow: t('badge'),
      title: t('title'),
      subtitle: t('subtitle'),
    })

  return ogCard({
    eyebrow: article.category?.name ?? t('title'),
    title: article.title,
    subtitle: article.summary,
    chips: [t('title')],
  })
}
