import type { Metadata } from 'next'
import Link from 'next/link'

import { categoryLook } from '@/packages/core/lib/category-look'
import { summarizeProduct } from '@/packages/core/lib/product-specs'
import {
  getCart,
  getStoreProduct,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { availableTrials } from '@/packages/core/lib/server/free-trials'
import { backend } from '@/packages/core/lib/server/backend'
import type { ApiResponse, ConfigurePreview } from '@/packages/core/types/api'
import { SpecIcon } from '@/packages/ui/components/store/spec-icon'
import { TrialBanner } from '@/packages/ui/components/store/trial-card'
import { ChevronDown, ChevronLeft } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { Configurator } from './configurator'

const PREFILL = /^[\w-]{1,64}$/

function prefill(query: { egg_id?: string; location_id?: string }) {
  const config: Record<string, string> = {}
  if (query.egg_id && PREFILL.test(query.egg_id)) config.egg_id = query.egg_id
  if (query.location_id && PREFILL.test(query.location_id)) {
    config.location_id = query.location_id
  }
  return config
}

type Props = {
  params: Promise<{ category: string; product: string }>
  searchParams: Promise<{
    egg_id?: string
    item?: string
    location_id?: string
    plan?: string
  }>
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { category, product } = await params
  const data = await getStoreProduct(category, product)
  return { title: data.name }
}

export default async function ProductPage({ params, searchParams }: Props) {
  const [{ category, product: slug }, query, t] = await Promise.all([
    params,
    searchParams,
    getTranslations('store'),
  ])
  const [product, trials] = await Promise.all([
    getStoreProduct(category, slug),
    availableTrials(),
  ])
  const trial = trials.find((entry) => entry.product.slug === slug)

  const itemId = parseId(query.item)
  const item = itemId
    ? (await getCart()).items.find(
        (i) => i.id === itemId && i.product.id === product.id
      )
    : undefined

  const { data: initial } = await backend<ApiResponse<ConfigurePreview>>(
    `store/products/${encodeURIComponent(category)}/${encodeURIComponent(slug)}/configure`,
    {
      method: 'POST',
      cart: true,
      body: item
        ? {
            plan_id: item.plan.id,
            config_options: item.config_values,
            checkout_config: item.checkout_config,
          }
        : { plan_id: parseId(query.plan), checkout_config: prefill(query) },
    }
  )

  const { tagline, specs } = summarizeProduct(product.description)
  const headline = specs
    .filter((spec) => !spec.detail && !spec.value)
    .slice(0, 4)
  const features = specs.filter((spec) => !headline.includes(spec))
  const look = categoryLook(
    product.category?.slug,
    product.category?.name,
    product.name
  )
  const Icon = look.icon

  return (
    <div className="mx-auto max-w-6xl space-y-8">
      <section className="relative overflow-hidden rounded-3xl border border-border/60 bg-card/40">
        {product.image_url ? (
          <img
            src={product.image_url}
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

        <div className="relative space-y-6 p-6 sm:p-10">
          <Link
            href={`/store/${product.category?.slug ?? category}`}
            className="inline-flex items-center gap-1 text-sm text-muted-foreground transition-colors hover:text-foreground"
          >
            <ChevronLeft className="size-4" />
            {product.category?.name ?? t('title')}
          </Link>

          <div className="flex flex-col gap-6 sm:flex-row sm:items-center">
            <span className="flex size-16 shrink-0 items-center justify-center rounded-2xl border border-white/10 bg-background/40 backdrop-blur-sm">
              <Icon className={cn('size-8', look.color)} />
            </span>
            <div className="min-w-0 space-y-2">
              <h1 className="break-words font-mono text-3xl font-bold tracking-tight sm:text-4xl">
                {product.name}
              </h1>
              {tagline && (
                <p className="max-w-2xl text-muted-foreground sm:text-lg">
                  {tagline}
                </p>
              )}
              {item && <p className="text-sm text-primary">{t('editing')}</p>}
            </div>
          </div>

          {headline.length > 0 && (
            <div className="flex flex-wrap gap-2">
              {headline.map((spec) => (
                <span
                  key={spec.label}
                  className="inline-flex items-center gap-2 rounded-full border border-border/60 bg-background/50 px-3.5 py-1.5 text-sm font-medium backdrop-blur-sm"
                >
                  <SpecIcon kind={spec.kind} className="size-4 text-primary" />
                  {spec.label}
                </span>
              ))}
            </div>
          )}
        </div>
      </section>

      {features.length > 0 && (
        <section className="space-y-4">
          <h2 className="text-xl font-bold tracking-tight">{t('included')}</h2>
          <div className="grid gap-3 sm:grid-cols-2">
            {features.map((spec) => (
              <div
                key={spec.label}
                className="flex gap-3 rounded-xl border border-border/60 bg-card/40 p-4"
              >
                <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                  <SpecIcon kind={spec.kind} className="size-4" />
                </span>
                <div className="min-w-0">
                  <p className="text-sm font-semibold">
                    {spec.label}
                    {spec.value && (
                      <span className="ml-1.5 font-normal text-muted-foreground">
                        · {spec.value}
                      </span>
                    )}
                  </p>
                  {spec.detail && spec.detail !== spec.value && (
                    <p className="mt-0.5 text-sm text-muted-foreground">
                      {spec.detail}
                    </p>
                  )}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {product.description && (
        <details
          className="group rounded-xl border border-border/60 bg-card/40 [&_summary::-webkit-details-marker]:hidden"
          open={specs.length === 0}
        >
          <summary className="flex cursor-pointer list-none items-center justify-between gap-3 px-5 py-4 text-sm font-semibold">
            {t('fullDescription')}
            <ChevronDown className="size-4 text-muted-foreground transition-transform group-open:rotate-180" />
          </summary>
          <div
            className="prose prose-sm max-w-none border-t border-border/60 px-5 py-4 dark:prose-invert"
            dangerouslySetInnerHTML={{ __html: product.description }}
          />
        </details>
      )}

      {trial && <TrialBanner trial={trial} />}

      <Configurator
        category={category}
        product={product}
        initial={initial}
        itemId={item?.id}
      />
    </div>
  )
}
