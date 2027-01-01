'use client'

import { useMemo } from 'react'

import { usePathname, useRouter, useSearchParams } from 'next/navigation'

import type { StoreCategory, StoreProduct } from '@/packages/core/types/api'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { ProductCard } from '@/packages/ui/components/store/product-card'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/packages/ui/components/ui/select'
import { Switch } from '@/packages/ui/components/ui/switch'
import { PackageSearch } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

const SORTS = ['recommended', 'price-asc', 'price-desc'] as const
type Sort = (typeof SORTS)[number]

function price(product: StoreProduct): number {
  const value = product.starting_from
  if (!value?.available) return Number.POSITIVE_INFINITY
  return value.free
    ? 0
    : Number(value.price?.amount ?? Number.POSITIVE_INFINITY)
}

interface ProductBrowserProps {
  categorySlug: string
  products: StoreProduct[]
  subcategories: StoreCategory[]
}

export function ProductBrowser({
  categorySlug,
  products,
  subcategories,
}: ProductBrowserProps) {
  const t = useTranslations('store.browse')
  const router = useRouter()
  const pathname = usePathname()
  const params = useSearchParams()

  const filters = subcategories.filter((sub) =>
    products.some((product) => product.category?.slug === sub.slug)
  )
  const filter = filters.some((sub) => sub.slug === params.get('type'))
    ? params.get('type')
    : null
  const showFilters =
    filters.length > 1 ||
    (filters.length === 1 &&
      products.some((product) => product.category?.slug !== filters[0].slug))
  const sort: Sort =
    SORTS.find((value) => value === params.get('sort')) ?? 'recommended'
  const inStockOnly = params.get('stock') === '1'

  const update = (changes: Record<string, string | null>) => {
    const next = new URLSearchParams(params)
    for (const [key, value] of Object.entries(changes)) {
      if (value) next.set(key, value)
      else next.delete(key)
    }
    const query = next.toString()
    router.replace(query ? `${pathname}?${query}` : pathname, { scroll: false })
  }

  const visible = useMemo(() => {
    const list = products.filter(
      (product) =>
        (!filter || product.category?.slug === filter) &&
        (!inStockOnly || product.in_stock)
    )
    if (sort === 'recommended') return list
    return [...list].sort((a, b) =>
      sort === 'price-asc' ? price(a) - price(b) : price(b) - price(a)
    )
  }, [products, filter, inStockOnly, sort])

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        {showFilters ? (
          <div
            className="flex flex-wrap gap-2"
            role="group"
            aria-label={t('filter')}
          >
            {[{ slug: null, name: t('all') }, ...filters].map((option) => (
              <button
                key={option.slug ?? 'all'}
                type="button"
                aria-pressed={filter === option.slug}
                onClick={() => update({ type: option.slug })}
                className={cn(
                  'rounded-full border px-3.5 py-1.5 text-sm font-medium transition-colors',
                  filter === option.slug
                    ? 'border-primary bg-primary/10 text-primary'
                    : 'border-border/60 text-muted-foreground hover:border-border hover:text-foreground'
                )}
              >
                {option.name}
              </button>
            ))}
          </div>
        ) : (
          <span />
        )}

        <div className="flex flex-wrap items-center gap-4">
          <label className="flex items-center gap-2 text-sm text-muted-foreground">
            <Switch
              checked={inStockOnly}
              onCheckedChange={(value) => update({ stock: value ? '1' : null })}
            />
            {t('inStock')}
          </label>
          <Select
            value={sort}
            onValueChange={(value) =>
              update({ sort: value === 'recommended' ? null : value })
            }
          >
            <SelectTrigger className="h-9 w-44" aria-label={t('sort')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {SORTS.map((value) => (
                <SelectItem key={value} value={value}>
                  {t(`sorts.${value}`)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </div>

      {visible.length === 0 ? (
        <EmptyState icon={PackageSearch} title={t('empty')} />
      ) : (
        <div className="grid gap-5 lg:grid-cols-2">
          {visible.map((product) => (
            <ProductCard
              key={product.id}
              product={product}
              href={`/store/${product.category?.slug ?? categorySlug}/${product.slug}`}
            />
          ))}
        </div>
      )}
    </div>
  )
}
