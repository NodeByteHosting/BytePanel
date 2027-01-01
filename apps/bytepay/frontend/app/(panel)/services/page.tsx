import type { Metadata } from 'next'
import Link from 'next/link'

import { listServices, parseId } from '@/packages/core/lib/server/client-area'
import type { ServiceStatus } from '@/packages/core/types/api'
import {
  BillingCycle,
  ServicePrice,
} from '@/packages/ui/components/panel/billing'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { ServiceStatusBadge } from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import { ChevronRight, Server } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('services')
  return { title: t('title') }
}

const STATUSES: ServiceStatus[] = [
  'active',
  'pending',
  'suspended',
  'cancelled',
]

export default async function ServicesPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string; page?: string }>
}) {
  const params = await searchParams
  const status = STATUSES.includes(params.status as ServiceStatus)
    ? (params.status as ServiceStatus)
    : undefined
  const page = parseId(params.page) ?? 1

  const [services, t, format] = await Promise.all([
    listServices({ status, page }),
    getTranslations(),
    getFormatter(),
  ])

  return (
    <div className="mx-auto max-w-6xl space-y-6">
      <PageHeader
        title={t('services.title')}
        description={t('services.subtitle')}
      />

      <FilterTabs
        path="/services"
        param="status"
        current={status}
        options={[
          { value: undefined, label: t('common.all') },
          ...STATUSES.map((value) => ({
            value,
            label: t(`status.service.${value}`),
          })),
        ]}
      />

      {services.data.length === 0 ? (
        <EmptyState
          icon={Server}
          title={
            status
              ? t('services.emptyFiltered', {
                  status: t(`status.service.${status}`).toLowerCase(),
                })
              : t('services.empty')
          }
          action={
            !status && (
              <Button asChild className="rounded-full">
                <Link href="/store">{t('dashboard.browseStore')}</Link>
              </Button>
            )
          }
        />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {/* Column headings (desktop) */}
          <div className="hidden grid-cols-[minmax(0,1fr)_10rem_9rem_9rem_1rem] gap-4 border-b border-border/60 px-4 py-2.5 text-xs font-medium uppercase tracking-wide text-muted-foreground md:grid">
            <span>{t('services.columns.service')}</span>
            <span>{t('services.columns.price')}</span>
            <span>{t('services.columns.renews')}</span>
            <span>{t('services.columns.status')}</span>
            <span />
          </div>
          <ul className="divide-y divide-border/60">
            {services.data.map((service) => (
              <li key={service.id}>
                <Link
                  href={`/services/${service.id}`}
                  className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 px-4 py-3.5 transition-colors hover:bg-muted/40 md:grid-cols-[minmax(0,1fr)_10rem_9rem_9rem_1rem]"
                >
                  <div className="min-w-0">
                    <p className="truncate font-medium">{service.label}</p>
                    <p className="truncate text-sm text-muted-foreground">
                      {service.product.category
                        ? `${service.product.category.name} · `
                        : ''}
                      {service.product.name}
                    </p>
                  </div>
                  <div className="text-sm max-md:col-start-1 max-md:row-start-2">
                    <ServicePrice service={service} />
                  </div>
                  <div className="hidden text-sm text-muted-foreground md:block">
                    {service.expires_at && service.plan.type === 'recurring' ? (
                      format.dateTime(new Date(service.expires_at), {
                        dateStyle: 'medium',
                      })
                    ) : (
                      <BillingCycle plan={service.plan} />
                    )}
                  </div>
                  <div className="max-md:col-start-2 max-md:row-span-2 max-md:row-start-1 max-md:self-center">
                    <ServiceStatusBadge service={service} />
                  </div>
                  <ChevronRight className="hidden size-4 text-muted-foreground md:block" />
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}

      <ListPagination
        meta={services.meta}
        path="/services"
        params={{ status }}
      />
    </div>
  )
}
