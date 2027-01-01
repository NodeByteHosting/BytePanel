import { useTranslations } from 'next-intl'

import type { InvoiceSummary, ServiceSummary } from '@/packages/core/types/api'

/** "Monthly", "Every 3 months", "One-time"… for a service's plan. */
export function BillingCycle({ plan }: { plan: ServiceSummary['plan'] }) {
  const t = useTranslations('billing')

  if (plan.type === 'free') return <>{t('free')}</>
  if (plan.type === 'one-time' || !plan.billing_unit) return <>{t('oneTime')}</>
  return <>{t(`cycle.${plan.billing_unit}`, { count: plan.billing_period })}</>
}

/** Price with a short cycle suffix: "$10.00 /mo". */
export function ServicePrice({ service }: { service: Pick<ServiceSummary, 'price' | 'plan'> }) {
  const t = useTranslations('billing')
  const { plan } = service

  if (plan.type === 'free') return <>{t('free')}</>

  return (
    <span className="whitespace-nowrap">
      <span className="font-medium tabular-nums">{service.price.formatted}</span>
      {plan.type === 'recurring' && plan.billing_unit && (
        <span className="text-muted-foreground"> {t(`perCycle.${plan.billing_unit}`, { count: plan.billing_period })}</span>
      )}
    </span>
  )
}

/** "Invoice #2026-0012", or "Pro forma #41" for unnumbered invoices. */
export function InvoiceTitle({ invoice }: { invoice: Pick<InvoiceSummary, 'id' | 'number' | 'proforma'> }) {
  const t = useTranslations('invoices')
  if (invoice.number) return <>{t('number', { number: invoice.number })}</>
  if (invoice.proforma) return <>{t('proforma', { id: invoice.id })}</>
  return <>{t('number', { number: invoice.id })}</>
}
