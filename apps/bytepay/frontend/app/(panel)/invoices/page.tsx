import type { Metadata } from 'next'
import Link from 'next/link'

import { listInvoices, parseId } from '@/packages/core/lib/server/client-area'
import type { InvoiceStatus } from '@/packages/core/types/api'
import { InvoiceTitle } from '@/packages/ui/components/panel/billing'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { InvoiceStatusBadge } from '@/packages/ui/components/panel/status-badge'
import { ChevronRight, Receipt } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('invoices')
  return { title: t('title') }
}

const STATUSES: InvoiceStatus[] = ['pending', 'paid', 'cancelled']

export default async function InvoicesPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string; page?: string }>
}) {
  const params = await searchParams
  const status = STATUSES.includes(params.status as InvoiceStatus)
    ? (params.status as InvoiceStatus)
    : undefined
  const page = parseId(params.page) ?? 1

  const [invoices, t, format] = await Promise.all([
    listInvoices({ status, page }),
    getTranslations(),
    getFormatter(),
  ])
  const date = (value: string) =>
    format.dateTime(new Date(value), { dateStyle: 'medium' })

  return (
    <div className="mx-auto max-w-6xl space-y-6">
      <PageHeader
        title={t('invoices.title')}
        description={t('invoices.subtitle')}
      />

      <FilterTabs
        path="/invoices"
        param="status"
        current={status}
        options={[
          { value: undefined, label: t('invoices.filters.all') },
          ...STATUSES.map((value) => ({
            value,
            label: t(`invoices.filters.${value}`),
          })),
        ]}
      />

      {invoices.data.length === 0 ? (
        <EmptyState
          icon={Receipt}
          title={
            status
              ? t('invoices.emptyFiltered', {
                  status: t(`invoices.filters.${status}`).toLowerCase(),
                })
              : t('invoices.empty')
          }
        />
      ) : (
        <div className="overflow-hidden rounded-xl border border-border/60 bg-card/60">
          <div className="hidden grid-cols-[minmax(0,1fr)_8rem_8rem_8rem_10rem_1rem] gap-4 border-b border-border/60 px-4 py-2.5 text-xs font-medium uppercase tracking-wide text-muted-foreground md:grid">
            <span>{t('invoices.columns.invoice')}</span>
            <span>{t('invoices.columns.date')}</span>
            <span>{t('invoices.columns.due')}</span>
            <span className="text-right">{t('invoices.columns.total')}</span>
            <span>{t('invoices.columns.status')}</span>
            <span />
          </div>
          <ul className="divide-y divide-border/60">
            {invoices.data.map((invoice) => (
              <li key={invoice.id}>
                <Link
                  href={`/invoices/${invoice.id}`}
                  className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 px-4 py-3.5 transition-colors hover:bg-muted/40 md:grid-cols-[minmax(0,1fr)_8rem_8rem_8rem_10rem_1rem]"
                >
                  <div className="min-w-0">
                    <p className="truncate font-medium">
                      <InvoiceTitle invoice={invoice} />
                    </p>
                    {invoice.description && (
                      <p className="truncate text-sm text-muted-foreground">
                        {invoice.description}
                        {invoice.item_count > 1 &&
                          ` +${invoice.item_count - 1}`}
                      </p>
                    )}
                  </div>
                  <span className="hidden text-sm text-muted-foreground md:block">
                    {date(invoice.created_at)}
                  </span>
                  <span className="hidden text-sm text-muted-foreground md:block">
                    {invoice.due_at ? date(invoice.due_at) : t('common.none')}
                  </span>
                  <span className="text-right font-semibold tabular-nums max-md:col-start-2 max-md:row-start-1">
                    {invoice.total.formatted}
                  </span>
                  <div className="max-md:col-start-2 max-md:row-start-2 max-md:justify-self-end">
                    <InvoiceStatusBadge invoice={invoice} />
                  </div>
                  <ChevronRight className="hidden size-4 text-muted-foreground md:block" />
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}

      <ListPagination
        meta={invoices.meta}
        path="/invoices"
        params={{ status }}
      />
    </div>
  )
}
