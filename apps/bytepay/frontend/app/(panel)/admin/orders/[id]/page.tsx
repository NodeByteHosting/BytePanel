import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { getAdminOrder, requireAdmin } from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { ServiceStatusBadge } from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import { getFormatter, getTranslations } from 'next-intl/server'

import { FraudBadge } from '../fraud-badge'
import { FraudReview } from './fraud-review'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const t = await getTranslations('admin.orders')
  const id = parseId((await params).id)
  return id ? { title: t('order', { id }) } : {}
}

export default async function AdminOrderPage({ params }: Props) {
  await requireAdmin('admin.orders.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [order, t, tCommon, format] = await Promise.all([
    getAdminOrder(id),
    getTranslations('admin.orders'),
    getTranslations('admin.common'),
    getFormatter(),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/orders', label: t('title') }}
        title={t('order', { id: order.id })}
        description={[
          order.user?.name,
          order.created_at &&
            format.dateTime(new Date(order.created_at), {
              dateStyle: 'medium',
              timeStyle: 'short',
            }),
        ]
          .filter(Boolean)
          .join(' · ')}
        actions={
          order.user && (
            <Button asChild variant="outline" className="rounded-full">
              <Link href={`/admin/users/${order.user.id}`}>
                {tCommon('customer')}
              </Link>
            </Button>
          )
        }
      />

      {order.fraud && (
        <SectionCard
          title={t('fraud.title')}
          action={<FraudBadge fraud={order.fraud} />}
        >
          <div className="grid gap-5">
            {order.fraud.held && (
              <div className="grid gap-3 rounded-xl border border-amber-500/30 bg-amber-500/5 p-4 text-sm">
                <p>{t('fraud.heldHint')}</p>
                {order.can_review && <FraudReview orderId={order.id} paid={order.has_payments} />}
              </div>
            )}
            <dl className="grid gap-4 text-sm sm:grid-cols-3">
              <div className="grid gap-0.5">
                <dt className="text-xs uppercase tracking-wide text-muted-foreground">
                  {t('fraud.score')}
                </dt>
                <dd className="font-semibold tabular-nums">
                  {order.fraud.score ?? tCommon('none')}
                  <span className="font-normal text-muted-foreground">
                    {' '}
                    / 100
                  </span>
                </dd>
              </div>
              <div className="grid gap-0.5">
                <dt className="text-xs uppercase tracking-wide text-muted-foreground">
                  {t('fraud.ip')}
                </dt>
                <dd className="font-mono text-xs">
                  {[order.fraud.ip_address, order.fraud.country]
                    .filter(Boolean)
                    .join(' · ') || tCommon('none')}
                </dd>
              </div>
              <div className="grid gap-0.5">
                <dt className="text-xs uppercase tracking-wide text-muted-foreground">
                  {t('fraud.context')}
                </dt>
                <dd>{t(`fraud.contexts.${order.fraud.context}`)}</dd>
              </div>
            </dl>
            {order.fraud.rules.length > 0 && (
              <div className="grid gap-1.5 text-sm">
                <p className="text-xs uppercase tracking-wide text-muted-foreground">
                  {t('fraud.rules')}
                </p>
                <ul className="list-inside list-disc text-muted-foreground">
                  {order.fraud.rules.map((rule) => (
                    <li key={rule}>{rule}</li>
                  ))}
                </ul>
              </div>
            )}
            <p className="text-xs text-muted-foreground">
              {[
                order.fraud.reference &&
                  t('fraud.reference', { id: order.fraud.reference }),
                order.fraud.decided_at &&
                  t('fraud.decidedBy', {
                    name: order.fraud.decided_by?.name ?? tCommon('none'),
                    date: format.dateTime(new Date(order.fraud.decided_at), {
                      dateStyle: 'medium',
                      timeStyle: 'short',
                    }),
                  }),
                order.fraud.credits_remaining !== null &&
                  t('fraud.credits', { count: order.fraud.credits_remaining }),
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
          </div>
        </SectionCard>
      )}

      <SectionCard title={t('services')}>
        <ul className="divide-y divide-border/40">
          {order.services.map((service) => (
            <li
              key={service.id}
              className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
            >
              <div className="min-w-0">
                <Link
                  href={`/admin/services/${service.id}`}
                  className="font-medium hover:text-primary hover:underline"
                >
                  {service.label}
                </Link>
                <p className="text-xs text-muted-foreground">
                  {[
                    service.product,
                    service.plan,
                    service.quantity > 1 && `× ${service.quantity}`,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
              <div className="flex items-center gap-3">
                <span className="text-sm font-semibold tabular-nums">
                  {service.price.formatted}
                </span>
                <ServiceStatusBadge
                  service={{
                    status: service.status,
                    cancellation_pending: false,
                  }}
                />
              </div>
            </li>
          ))}
        </ul>
        <div className="mt-4 flex items-center justify-between border-t border-border/60 pt-4">
          <div className="flex flex-wrap gap-2">
            {order.invoice_ids.map((invoiceId) => (
              <Button
                key={invoiceId}
                asChild
                variant="outline"
                size="sm"
                className="rounded-full"
              >
                <Link href={`/admin/invoices/${invoiceId}`}>#{invoiceId}</Link>
              </Button>
            ))}
          </div>
          <span className="text-base font-bold tabular-nums">
            {order.total.formatted}
          </span>
        </div>
      </SectionCard>
    </>
  )
}
