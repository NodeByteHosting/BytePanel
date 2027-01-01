import { Suspense } from 'react'

import type { Metadata } from 'next'
import Link from 'next/link'
import { redirect } from 'next/navigation'

import { categoryLook } from '@/packages/core/lib/category-look'
import { getStoreCategory } from '@/packages/core/lib/server/client-area'
import { ChevronLeft } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { ProductBrowser } from './product-browser'

type Props = { params: Promise<{ category: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const category = await getStoreCategory((await params).category)
  return { title: category.name }
}

export default async function StoreCategoryPage({ params }: Props) {
  const [category, t] = await Promise.all([
    getStoreCategory((await params).category),
    getTranslations('store'),
  ])

  // Subcategories (e.g. Intel / AMD under VPS) are filters on their parent's page
  if (category.parent)
    redirect(
      `/store/${category.parent.slug}?type=${encodeURIComponent(category.slug)}`
    )

  const look = categoryLook(category.slug, category.name)
  const Icon = look.icon

  return (
    <div className="mx-auto max-w-6xl space-y-8">
      <section className="relative overflow-hidden rounded-3xl border border-border/60 bg-card/40">
        {category.image_url ? (
          <img
            src={category.image_url}
            alt=""
            className="absolute inset-0 size-full object-cover opacity-20"
          />
        ) : (
          <div
            aria-hidden
            className={cn(
              'absolute inset-0 bg-linear-to-br opacity-70',
              look.gradient
            )}
          />
        )}
        <div className="absolute inset-0 bg-[linear-gradient(currentColor_1px,transparent_1px),linear-gradient(90deg,currentColor_1px,transparent_1px)] bg-size-[48px_48px] text-foreground/[0.03] mask-[radial-gradient(ellipse_70%_80%_at_80%_20%,black_30%,transparent_100%)]" />
        <div className="relative space-y-5 p-6 sm:p-10">
          <Link
            href="/store"
            className="inline-flex items-center gap-1 text-sm text-muted-foreground transition-colors hover:text-foreground"
          >
            <ChevronLeft className="size-4" />
            {t('title')}
          </Link>
          <div className="flex flex-col gap-5 sm:flex-row sm:items-center">
            <span className="flex size-16 shrink-0 items-center justify-center rounded-2xl border border-white/10 bg-background/40 backdrop-blur-sm">
              <Icon className={cn('size-8', look.color)} />
            </span>
            <h1 className="text-3xl font-bold tracking-tight sm:text-5xl">
              {category.name}
            </h1>
          </div>
          {category.description && (
            <div
              className="prose prose-sm max-w-3xl text-muted-foreground dark:prose-invert sm:prose-base"
              dangerouslySetInnerHTML={{ __html: category.description }}
            />
          )}
        </div>
      </section>

      <Suspense>
        <ProductBrowser
          categorySlug={category.slug}
          products={category.products}
          subcategories={category.children}
        />
      </Suspense>
    </div>
  )
}
