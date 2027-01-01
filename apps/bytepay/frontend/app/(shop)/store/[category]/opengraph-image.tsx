import { getStoreCategory } from '@/packages/core/lib/server/client-area'
import { ogCard, plainText } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte store category'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

type Props = { params: Promise<{ category: string }> }

export default async function Image({ params }: Props) {
  const { category: slug } = await params
  const [category, t] = await Promise.all([
    getStoreCategory(slug).catch(() => null),
    getTranslations('store'),
  ])
  if (!category) return ogCard({ eyebrow: t('title'), title: t('subtitle') })

  return ogCard({
    eyebrow: category.parent
      ? `${t('title')} · ${category.parent.name}`
      : t('title'),
    title: category.name,
    subtitle: plainText(category.description) || t('subtitle'),
    chips: [
      ...category.children.map((child) => child.name),
      ...category.products.map((product) => product.name),
    ],
  })
}
