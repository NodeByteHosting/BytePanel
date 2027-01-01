import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminService,
  getAdminServiceOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import {
  BillingCycle,
  ServicePrice,
} from '@/packages/ui/components/panel/billing'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import {
  InvoiceStatusBadge,
  ServiceStatusBadge,
} from '@/packages/ui/components/panel/status-badge'
import { getFormatter, getTranslations } from 'next-intl/server'

import { ServiceEditor } from '../service-editor'
import {
  CancelServiceButton,
  WithdrawCancellationButton,
} from './cancellation-controls'
import { DeleteServiceButton } from './delete-service-button'
import { ServiceActions } from './service-actions'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminService(id)).label } : {}
}

function Row({
  label,
  children,
}: {
  label: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <div className="grid gap-0.5">
      <dt className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </dt>
      <dd className="text-sm font-medium">{children}</dd>
    </div>
  )
}

export default async function AdminServicePage({ params }: Props) {
  const admin = await requireAdmin('admin.services.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [service, t, tCommon, tService, tCancel, format] = await Promise.all([
    getAdminService(id),
    getTranslations('admin.services'),
    getTranslations('admin.common'),
    getTranslations('services.detail'),
    getTranslations('admin.cancellations'),
    getFormatter(),
  ])
  const date = (value: string | null) =>
    value
      ? format.dateTime(new Date(value), { dateStyle: 'medium' })
      : tCommon('none')
  const canUpdate = can(admin, 'admin.services.update')
  const options = canUpdate
    ? await getAdminServiceOptions(service.user?.id)
    : null

  return (
    <>
      <PageHeader
        back={{ href: '/admin/services', label: t('title') }}
        title={service.label}
        badge={<ServiceStatusBadge service={service} />}
        actions={
          <>
            {service.cancellable &&
              !service.cancellation &&
              can(admin, 'admin.service_cancellations.create') && (
                <CancelServiceButton serviceId={service.id} />
              )}
            {service.can.delete && (
              <DeleteServiceButton
                serviceId={service.id}
                canTerminate={
                  !!service.server &&
                  !['pending', 'cancelled'].includes(service.status)
                }
              />
            )}
          </>
        }
        description={[
          `#${service.id}`,
          service.product.category?.name,
          service.product.name,
        ]
          .filter(Boolean)
          .join(' · ')}
      />

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <div className="space-y-6">
          <SectionCard title={tService('overview')}>
            <dl className="grid gap-5 sm:grid-cols-2">
              <Row label={tCommon('customer')}>
                {service.user ? (
                  <Link
                    href={`/admin/users/${service.user.id}`}
                    className="hover:text-primary hover:underline"
                  >
                    {service.user.name}
                    <span className="block text-xs font-normal text-muted-foreground">
                      {service.user.email}
                    </span>
                  </Link>
                ) : (
                  tCommon('none')
                )}
              </Row>
              <Row label={t('price')}>
                <ServicePrice service={service} />
              </Row>
              <Row label={tService('billingCycle')}>
                <BillingCycle plan={service.plan} />
              </Row>
              <Row label={t('renews')}>{date(service.expires_at)}</Row>
              <Row label={tCommon('created')}>{date(service.created_at)}</Row>
              <Row label={t('server')}>
                {service.server
                  ? `${service.server.name} (${service.server.extension})`
                  : t('noServer')}
              </Row>
              {service.order_id && (
                <Row label={t('orderLabel')}>
                  <Link
                    href={`/admin/orders/${service.order_id}`}
                    className="hover:text-primary hover:underline"
                  >
                    {t('order', { id: service.order_id })}
                  </Link>
                </Row>
              )}
              {service.billing_agreement && (
                <Row label={t('autoPay')}>{service.billing_agreement.name}</Row>
              )}
            </dl>
          </SectionCard>

          {service.cancellation && (
            <section className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-5 text-sm">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="font-semibold">{t('cancellation')}</p>
                {service.cancellation.type === 'end_of_period' &&
                  service.status !== 'cancelled' &&
                  can(admin, 'admin.service_cancellations.delete') && (
                    <WithdrawCancellationButton
                      cancellationId={service.cancellation.id}
                      serviceId={service.id}
                    />
                  )}
              </div>
              <p className="mt-1 text-muted-foreground">
                {[
                  tCancel(`types.${service.cancellation.type}`),
                  date(service.cancellation.created_at),
                ].join(' · ')}
              </p>
              {service.cancellation.reason && (
                <p className="mt-2 whitespace-pre-wrap">
                  {service.cancellation.reason}
                </p>
              )}
            </section>
          )}

          {options && (
            <SectionCard title={t('edit')}>
              <ServiceEditor
                key={JSON.stringify([
                  service.edit,
                  service.unit_price,
                  service.status,
                  service.currency_code,
                ])}
                options={options}
                service={service}
              />
            </SectionCard>
          )}

          {service.invoices.length > 0 && (
            <SectionCard title={t('invoices')}>
              <ul className="divide-y divide-border/40">
                {service.invoices.map((invoice) => (
                  <li
                    key={invoice.id}
                    className="flex items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
                  >
                    <Link
                      href={`/admin/invoices/${invoice.id}`}
                      className="text-sm font-medium hover:text-primary hover:underline"
                    >
                      {invoice.number ?? `#${invoice.id}`}
                      <span className="ml-2 font-normal text-muted-foreground">
                        {date(invoice.due_at)}
                      </span>
                    </Link>
                    <span className="flex items-center gap-3">
                      <span className="text-sm tabular-nums">
                        {invoice.total.formatted}
                      </span>
                      <InvoiceStatusBadge
                        invoice={{
                          status: invoice.status,
                          payment_processing: false,
                        }}
                      />
                    </span>
                  </li>
                ))}
              </ul>
            </SectionCard>
          )}
        </div>

        <div className="space-y-6">
          {service.actions.length > 0 && (
            <SectionCard title={t('actions')}>
              <ServiceActions service={service} />
            </SectionCard>
          )}

          {service.config_options.length > 0 && (
            <SectionCard title={t('config')}>
              <dl className="grid gap-4">
                {service.config_options.map((option) => (
                  <Row key={option.name} label={option.name}>
                    {option.value ?? tCommon('none')}
                  </Row>
                ))}
              </dl>
            </SectionCard>
          )}

          {service.properties.length > 0 && (
            <SectionCard title={t('properties')}>
              <dl className="grid gap-4">
                {service.properties.map((property) => (
                  <Row key={property.key} label={property.name ?? property.key}>
                    <span className="break-all font-mono text-xs">
                      {property.value || tCommon('none')}
                    </span>
                  </Row>
                ))}
              </dl>
            </SectionCard>
          )}
        </div>
      </div>
    </>
  )
}
