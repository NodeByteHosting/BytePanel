import { summarizeProduct } from '@/packages/core/lib/product-specs'
import { getStoreProduct } from '@/packages/core/lib/server/client-area'
import { ogCard, plainText } from '@/packages/ui/og/og-card'
import { getTranslations } from 'next-intl/server'

export const alt = 'NodeByte product'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

type Props = { params: Promise<{ category: string; product: string }> }

export default async function Image({ params }: Props) {
  const { category, product: slug } = await params
  const [product, t] = await Promise.all([
    getStoreProduct(category, slug).catch(() => null),
    getTranslations('store'),
  ])
  if (!product) return ogCard({ eyebrow: t('title'), title: t('subtitle') })

  const { tagline, specs } = summarizeProduct(product.description)
  const price = product.starting_from?.price?.formatted

  return ogCard({
    eyebrow: product.category?.name ?? t('title'),
    title: product.name,
    subtitle: tagline ?? plainText(product.description),
    chips: specs.map((spec) =>
      spec.value ? `${spec.value} ${spec.label}` : spec.label
    ),
    highlight: price ? { label: t('from'), value: price } : null,
  })
}
