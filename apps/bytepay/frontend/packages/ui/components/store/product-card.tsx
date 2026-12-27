import Link from 'next/link'

import {
  type ProductSpec,
  type SpecKind,
  summarizeProduct,
} from '@/packages/core/lib/product-specs'
import type { StoreProduct } from '@/packages/core/types/api'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Archive,
  ArrowRight,
  Check,
  Cpu,
  HardDrive,
  type LucideIcon,
  MemoryStick,
  Network,
  PackageX,
  Shield,
} from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

const SPEC_ICONS: Record<SpecKind, LucideIcon> = {
  cpu: Cpu,
  memory: MemoryStick,
  storage: HardDrive,
  network: Network,
  shield: Shield,
  backup: Archive,
  other: Check,
}

function SpecRow({ spec }: { spec: ProductSpec }) {
  const Icon = SPEC_ICONS[spec.kind]

  return (
    <li className="flex gap-3 py-2.5 first:pt-0 last:pb-0">
      <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-md bg-primary/10 text-primary">
        <Icon className="size-3.5" aria-hidden />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-baseline justify-between gap-x-3">
          <span
            className={cn(
              'text-sm',
              spec.value ? 'text-muted-foreground' : 'font-medium'
            )}
          >
            {spec.label}
          </span>
          {spec.value && (
            <span className="text-sm font-semibold tabular-nums">
              {spec.value}
            </span>
          )}
        </div>
        {spec.detail && spec.detail !== spec.value && (
          <p className="mt-0.5 line-clamp-2 text-xs text-muted-foreground">
            {spec.detail}
          </p>
        )}
      </div>
    </li>
  )
}

/** Store plan card, styled after the plan cards on nodebyte.host. */
export function ProductCard({
  product,
  href,
}: {
  product: StoreProduct
  href: string
}) {
  const t = useTranslations()
  const { tagline, specs } = summarizeProduct(product.description)
  const price = product.starting_from
  const plan = price?.plan
  const outOfStock = !product.in_stock

  return (
    <article
      className={cn(
        'group relative flex flex-col overflow-hidden rounded-2xl border border-border/50 bg-card/40 backdrop-blur-sm transition-all duration-300',
        'hover:border-primary/40 hover:shadow-xl hover:shadow-primary/5',
        outOfStock && 'opacity-60'
      )}
    >
      {product.image_url && (
        <img
          src={product.image_url}
          alt=""
          className="aspect-[16/9] w-full object-cover"
        />
      )}

      <div className="flex flex-1 flex-col gap-5 p-6">
        <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
          <div className="min-w-0 flex-1 basis-56 space-y-1.5">
            <h2 className="break-words font-mono text-lg font-bold tracking-tight">
              {product.name}
            </h2>
            {tagline && (
              <p className="text-sm text-muted-foreground">{tagline}</p>
            )}
            {outOfStock && (
              <span className="inline-flex w-fit items-center rounded-full border border-destructive/30 bg-destructive/10 px-2.5 py-0.5 text-xs font-medium text-destructive">
                {t('store.outOfStock')}
              </span>
            )}
          </div>
          <div className="shrink-0 sm:text-right">
            {price?.free ? (
              <p className="text-3xl font-bold">{t('billing.free')}</p>
            ) : price?.available && price.price ? (
              <>
                <p className="whitespace-nowrap text-3xl font-bold leading-tight tabular-nums">
                  {price.price.formatted}
                  {plan?.type === 'recurring' && plan.billing_unit && (
                    <span className="ml-1 text-sm font-normal text-muted-foreground">
                      {t(`billing.perCycle.${plan.billing_unit}`, {
                        count: plan.billing_period,
                      })}
                    </span>
                  )}
                </p>
                {plan?.type === 'one-time' && (
                  <p className="text-xs text-muted-foreground">
                    {t('billing.oneTime')}
                  </p>
                )}
              </>
            ) : (
              <p className="text-sm text-muted-foreground">
                {t('store.unavailable')}
              </p>
            )}
          </div>
        </div>

        {specs.length > 0 && (
          <ul className="divide-y divide-border/40 border-t border-border/40 pt-4">
            {specs.map((spec) => (
              <SpecRow key={spec.label} spec={spec} />
            ))}
          </ul>
        )}

        <Button
          variant={outOfStock ? 'outline' : 'default'}
          className="mt-auto h-11 w-full gap-2 rounded-lg"
          disabled={outOfStock}
          asChild={!outOfStock}
        >
          {outOfStock ? (
            <span>
              <PackageX />
              {t('store.outOfStock')}
            </span>
          ) : (
            <Link href={href}>
              {t('store.configure')}
              <ArrowRight className="transition-transform group-hover:translate-x-0.5" />
            </Link>
          )}
        </Button>
      </div>
    </article>
  )
}
