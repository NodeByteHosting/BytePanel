'use client'

import { useState, useTransition } from 'react'

import Link from 'next/link'

import { categoryLook } from '@/packages/core/lib/category-look'
import { summarizeProduct } from '@/packages/core/lib/product-specs'
import type { CartData, CartItem } from '@/packages/core/types/api'
import { SpecIcon } from '@/packages/ui/components/store/spec-icon'
import { Button } from '@/packages/ui/components/ui/button'
import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Minus, Pencil, Plus, Tag, Trash2, X } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import {
  applyCouponAction,
  checkoutAction,
  removeCouponAction,
  removeItemAction,
  updateQuantityAction,
} from './actions'

export function CartView({
  cart,
  signedIn,
}: {
  cart: CartData
  signedIn: boolean
}) {
  const t = useTranslations('cart')
  const [pending, startTransition] = useTransition()
  const [coupon, setCoupon] = useState('')
  const [couponError, setCouponError] = useState<string | null>(null)
  const [tos, setTos] = useState(false)
  const [checkoutError, setCheckoutError] = useState<string | null>(null)

  const run = (
    action: () => Promise<{ ok: boolean; error?: string }>,
    onError?: (message: string) => void
  ) =>
    startTransition(async () => {
      const result = await action()
      if (!result.ok && result.error) (onError ?? toast.error)(result.error)
    })

  const checkout = () => {
    setCheckoutError(null)
    run(() => checkoutAction(tos), setCheckoutError)
  }

  return (
    <div
      className={cn(
        'grid gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]',
        pending && 'cursor-progress'
      )}
    >
      <ul className="space-y-3">
        {cart.items.map((item) => (
          <CartLine
            key={item.id}
            item={item}
            disabled={pending}
            onQuantity={(quantity) =>
              run(() => updateQuantityAction(item.id, quantity))
            }
            onRemove={() => run(() => removeItemAction(item.id))}
          />
        ))}
      </ul>

      <aside className="lg:sticky lg:top-20 lg:self-start">
        <div className="space-y-5 rounded-xl border border-border/60 bg-card/60 p-5">
          {/* Coupon */}
          {cart.coupon ? (
            <div className="flex items-center justify-between gap-2 rounded-lg border border-primary/30 bg-primary/5 px-3 py-2 text-sm">
              <span className="flex items-center gap-2 font-medium">
                <Tag className="size-4 text-primary" />
                {cart.coupon.code}
              </span>
              <Button
                variant="ghost"
                size="icon"
                className="size-7"
                disabled={pending}
                onClick={() => run(removeCouponAction)}
                aria-label={t('removeCoupon')}
              >
                <X />
              </Button>
            </div>
          ) : (
            <form
              className="grid gap-2"
              onSubmit={(event) => {
                event.preventDefault()
                setCouponError(null)
                run(async () => {
                  const result = await applyCouponAction(coupon)
                  if (result.ok) setCoupon('')
                  return result
                }, setCouponError)
              }}
            >
              <Label htmlFor="coupon">{t('coupon')}</Label>
              <div className="flex gap-2">
                <Input
                  id="coupon"
                  value={coupon}
                  onChange={(event) => setCoupon(event.target.value)}
                  className="h-10"
                  autoComplete="off"
                />
                <Button
                  type="submit"
                  variant="outline"
                  disabled={pending || !coupon.trim()}
                >
                  {t('apply')}
                </Button>
              </div>
              {couponError && (
                <p className="text-sm text-destructive">{couponError}</p>
              )}
            </form>
          )}

          <dl className="space-y-1.5 border-t border-border/60 pt-4 text-sm">
            {cart.tax && (
              <div className="flex justify-between text-xs text-muted-foreground">
                <dt>{t('includesTax')}</dt>
                <dd className="tabular-nums">{cart.tax.formatted}</dd>
              </div>
            )}
            <div className="flex items-baseline justify-between">
              <dt className="font-semibold">{t('dueToday')}</dt>
              <dd className="text-2xl font-bold tabular-nums">
                {cart.total?.formatted ?? '—'}
              </dd>
            </div>
          </dl>

          {signedIn ? (
            <>
              {cart.tos_url && (
                <div className="flex items-start gap-2">
                  <Checkbox
                    id="tos"
                    checked={tos}
                    onCheckedChange={(checked) => setTos(checked === true)}
                    className="mt-0.5"
                  />
                  <Label
                    htmlFor="tos"
                    className="font-normal leading-snug text-muted-foreground"
                  >
                    {t.rich('tos', {
                      link: (chunks) => (
                        <a
                          href={cart.tos_url!}
                          target="_blank"
                          rel="noreferrer"
                          className="text-primary hover:underline"
                        >
                          {chunks}
                        </a>
                      ),
                    })}
                  </Label>
                </div>
              )}
              {checkoutError && (
                <p className="text-sm text-destructive">{checkoutError}</p>
              )}
              <Button
                onClick={checkout}
                disabled={pending || (!!cart.tos_url && !tos)}
                className="h-11 w-full rounded-full"
              >
                {pending && <Spinner />}
                {t('checkout')}
              </Button>
            </>
          ) : (
            <div className="grid gap-2">
              <p className="text-sm text-muted-foreground">
                {t('signInToCheckout')}
              </p>
              <Button asChild className="h-11 rounded-full">
                <Link href="/login?next=/cart">{t('signIn')}</Link>
              </Button>
              <Button asChild variant="outline" className="h-11 rounded-full">
                <Link href="/register?next=/cart">{t('createAccount')}</Link>
              </Button>
            </div>
          )}
        </div>
      </aside>
    </div>
  )
}

function CartLine({
  item,
  disabled,
  onQuantity,
  onRemove,
}: {
  item: CartItem
  disabled: boolean
  onQuantity: (quantity: number) => void
  onRemove: () => void
}) {
  const t = useTranslations()
  const { plan } = item
  const { specs } = summarizeProduct(item.product.description)
  const headline = specs
    .filter((spec) => !spec.detail && !spec.value)
    .slice(0, 4)
  const features = specs.filter((spec) => !headline.includes(spec)).slice(0, 6)
  const look = categoryLook(
    item.product.category_slug,
    item.product.category_name,
    item.product.name
  )
  const Icon = look.icon
  const editHref = item.product.category_slug
    ? `/store/${item.product.category_slug}/${item.product.slug}?item=${item.id}`
    : null

  return (
    <li className="flex flex-col gap-4 rounded-2xl border border-border/60 bg-card/60 p-5 sm:flex-row sm:p-6">
      <div className="min-w-0 flex-1 space-y-4">
        <div className="flex items-center gap-3">
          <span className="flex size-11 shrink-0 items-center justify-center rounded-xl border border-white/10 bg-background/40">
            <Icon className={cn('size-5', look.color)} />
          </span>
          <div className="min-w-0">
            <p className="truncate font-mono font-bold">{item.product.name}</p>
            <p className="text-sm text-muted-foreground">
              {[
                item.product.category_name,
                plan.type === 'recurring' && plan.billing_unit
                  ? t(`billing.cycle.${plan.billing_unit}`, {
                      count: plan.billing_period,
                    })
                  : plan.type === 'free'
                    ? t('billing.free')
                    : t('billing.oneTime'),
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
          </div>
        </div>

        {(headline.length > 0 || item.config_options.length > 0) && (
          <div className="flex flex-wrap gap-2">
            {headline.map((spec) => (
              <span
                key={spec.label}
                className="inline-flex items-center gap-1.5 rounded-full border border-border/60 bg-background/40 px-3 py-1 text-xs font-medium"
              >
                <SpecIcon kind={spec.kind} className="size-3.5 text-primary" />
                {spec.label}
              </span>
            ))}
            {item.config_options.map((option) => (
              <span
                key={option.name}
                className="inline-flex items-center gap-1.5 rounded-full border border-primary/30 bg-primary/10 px-3 py-1 text-xs"
              >
                <span className="text-muted-foreground">{option.name}</span>
                <span className="font-semibold">{option.value}</span>
              </span>
            ))}
          </div>
        )}

        {features.length > 0 && (
          <ul className="grid gap-x-6 gap-y-1.5 text-sm sm:grid-cols-2">
            {features.map((spec) => (
              <li key={spec.label} className="flex min-w-0 items-center gap-2">
                <SpecIcon
                  kind={spec.kind}
                  className="size-3.5 shrink-0 text-primary"
                />
                <span className="truncate">
                  {spec.label}
                  {spec.value && (
                    <span className="text-muted-foreground">
                      {' '}
                      · {spec.value}
                    </span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
        <div className="flex flex-wrap items-center gap-2 pt-1">
          {editHref && (
            <Button asChild variant="ghost" size="sm" className="-ml-2">
              <Link href={editHref}>
                <Pencil />
                {t('cart.edit')}
              </Link>
            </Button>
          )}
          <Button
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={onRemove}
            className="text-muted-foreground hover:text-destructive"
          >
            <Trash2 />
            {t('cart.remove')}
          </Button>
        </div>
      </div>

      <div className="flex items-end justify-between gap-4 sm:flex-col sm:items-end">
        {item.product.allow_quantity === 'combined' ? (
          <div className="flex items-center rounded-full border border-border/70">
            <Button
              variant="ghost"
              size="icon"
              className="size-8 rounded-full"
              disabled={disabled}
              onClick={() => onQuantity(item.quantity - 1)}
              aria-label={t('cart.decrease')}
            >
              <Minus />
            </Button>
            <span className="w-8 text-center text-sm font-medium tabular-nums">
              {item.quantity}
            </span>
            <Button
              variant="ghost"
              size="icon"
              className="size-8 rounded-full"
              disabled={disabled}
              onClick={() => onQuantity(item.quantity + 1)}
              aria-label={t('cart.increase')}
            >
              <Plus />
            </Button>
          </div>
        ) : (
          <span />
        )}
        <div className="text-right">
          <p className="text-lg font-semibold tabular-nums">
            {item.total.formatted}
          </p>
          {item.discount && (
            <p className="text-xs text-emerald-600 dark:text-emerald-400">
              {t('cart.discount', { amount: item.discount.formatted })}
            </p>
          )}
          {item.setup_fee && (
            <p className="text-xs text-muted-foreground">
              {t('cart.includesSetup', { amount: item.setup_fee.formatted })}
            </p>
          )}
        </div>
      </div>
    </li>
  )
}
