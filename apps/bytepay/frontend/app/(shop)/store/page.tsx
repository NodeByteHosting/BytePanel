import type { Metadata } from 'next'

import { listStoreCategories } from '@/packages/core/lib/server/client-area'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { CategoryCard } from '@/packages/ui/components/store/category-card'
import { ShoppingBag, Sparkles } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('store')
  return { title: t('title') }
}

export default async function StorePage() {
  const [categories, t, tHome] = await Promise.all([
    listStoreCategories(),
    getTranslations('store'),
    getTranslations('home'),
  ])

  return (
    <div className="mx-auto max-w-6xl space-y-10">
      <section className="relative overflow-hidden rounded-3xl border border-border/60 bg-card/40 px-6 py-10 sm:px-10 sm:py-14">
        <div
          aria-hidden
          className="absolute inset-0 bg-linear-to-br from-primary/15 via-transparent to-accent/10"
        />
        <div className="absolute inset-0 bg-[linear-gradient(currentColor_1px,transparent_1px),linear-gradient(90deg,currentColor_1px,transparent_1px)] bg-size-[48px_48px] text-foreground/[0.03] mask-[radial-gradient(ellipse_70%_80%_at_80%_20%,black_30%,transparent_100%)]" />
        <div className="relative max-w-2xl space-y-4">
          <span className="inline-flex items-center gap-2 rounded-full border border-primary/20 bg-primary/10 px-3 py-1 text-xs font-medium text-primary">
            <Sparkles className="size-3.5" />
            {tHome('badge')}
          </span>
          <h1 className="text-3xl font-bold tracking-tight sm:text-5xl">
            {t('title')}
          </h1>
          <p className="text-lg text-muted-foreground">{t('subtitle')}</p>
        </div>
      </section>

      {categories.length === 0 ? (
        <EmptyState icon={ShoppingBag} title={t('empty')} />
      ) : (
        <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
          {categories.map((category) => (
            <CategoryCard
              key={category.id}
              category={category}
              cta={tHome('services.browse')}
            />
          ))}
        </div>
      )}
    </div>
  )
}
