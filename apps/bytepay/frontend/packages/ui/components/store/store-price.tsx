import type { StorePlan, StorePrice } from '@/packages/core/types/api'
import { useTranslations } from 'next-intl'

/** "$10.00 /mo", "Free" or "Unavailable" for a store price on a plan. */
export function StorePriceLabel({
  price,
  plan,
  className,
}: {
  price: StorePrice
  plan: StorePlan
  className?: string
}) {
  const t = useTranslations()

  if (price.free) return <span className={className}>{t('billing.free')}</span>
  if (!price.available || !price.price)
    return <span className={className}>{t('store.unavailable')}</span>

  return (
    <span className={className}>
      <span className="font-semibold tabular-nums">
        {price.price.formatted}
      </span>
      {plan.type === 'recurring' && plan.billing_unit && (
        <span className="text-muted-foreground">
          {' '}
          {t(`billing.perCycle.${plan.billing_unit}`, {
            count: plan.billing_period,
          })}
        </span>
      )}
      {plan.type === 'one-time' && (
        <span className="text-muted-foreground">
          {' '}
          {t('billing.oneTime').toLowerCase()}
        </span>
      )}
    </span>
  )
}
