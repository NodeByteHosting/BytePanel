import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminInvoices,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import {
  AdminRow,
  AdminTable,
  Cell,
  CellLink,
  EmptyRow,
} from '@/packages/ui/components/admin/admin-table'
import { SearchBar } from '@/packages/ui/components/admin/search-bar'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { InvoiceStatusBadge } from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import { Plus } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.invoices')
  return { title: t('title') }
}

const STATUSES = ['pending', 'paid', 'cancelled'] as const

type Props = {
  searchParams: Promise<{
    search?: string
    status?: string
    user_id?: string
    page?: string
  }>
}

export default async function AdminInvoicesPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.invoices.viewAny')
  const query = await searchParams
  const overdue = query.status === 'overdue'
  const status = STATUSES.find((value) => value === query.status)

  const [invoices, t, tCommon, tManage, tStatus, format] = await Promise.all([
    listAdminInvoices({
      search: query.search,
      status,
      overdue: overdue || undefined,
      user_id: parseId(query.user_id) ?? undefined,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.invoices'),
    getTranslations('admin.common'),
    getTranslations('admin.manage'),
    getTranslations('status.invoice'),
    getFormatter(),
  ])
  const filter = overdue ? 'overdue' : status

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.invoices.create') && (
            <Button asChild className="rounded-full">
              <Link href="/admin/invoices/new">
                <Plus className="size-4" />
                {tManage('new')}
              </Link>
            </Button>
          )
        }
      />
      <SearchBar
        path="/admin/invoices"
        value={query.search}
        keep={{ status: filter, user_id: query.user_id }}
      />
      <FilterTabs
        path="/admin/invoices"
        param="status"
        current={filter}
        options={[
          { value: undefined, label: tCommon('all') },
          { value: 'pending', label: tStatus('pending') },
          { value: 'overdue', label: t('overdue') },
          { value: 'paid', label: tStatus('paid') },
          { value: 'cancelled', label: tStatus('cancelled') },
        ]}
      />

      <AdminTable
        head={[
          t('number'),
          tCommon('customer'),
          t('total'),
          t('due'),
          tCommon('created'),
        ]}
      >
        {invoices.data.length === 0 ? (
          <EmptyRow colSpan={5}>{tCommon('noResults')}</EmptyRow>
        ) : (
          invoices.data.map((invoice) => {
            const late =
              invoice.status === 'pending' &&
              invoice.due_at &&
              new Date(invoice.due_at) < new Date()
            return (
              <AdminRow key={invoice.id}>
                <CellLink
                  href={`/admin/invoices/${invoice.id}`}
                  sub={<InvoiceStatusBadge invoice={invoice} />}
                >
                  {invoice.number ?? `#${invoice.id}`}
                </CellLink>
                <Cell>
                  {invoice.user ? (
                    <Link
                      href={`/admin/users/${invoice.user.id}`}
                      className="hover:text-primary hover:underline"
                    >
                      {invoice.user.name}
                    </Link>
                  ) : (
                    tCommon('none')
                  )}
                  {invoice.user && (
                    <div className="text-xs text-muted-foreground">
                      {invoice.user.email}
                    </div>
                  )}
                </Cell>
                <Cell className="whitespace-nowrap font-medium tabular-nums">
                  {invoice.total.formatted}
                </Cell>
                <Cell
                  className={
                    late
                      ? 'whitespace-nowrap font-medium text-amber-600 dark:text-amber-400'
                      : 'whitespace-nowrap text-muted-foreground'
                  }
                >
                  {invoice.due_at
                    ? format.dateTime(new Date(invoice.due_at), {
                        dateStyle: 'medium',
                      })
                    : tCommon('none')}
                </Cell>
                <Cell className="whitespace-nowrap text-muted-foreground">
                  {invoice.created_at &&
                    format.dateTime(new Date(invoice.created_at), {
                      dateStyle: 'medium',
                    })}
                </Cell>
              </AdminRow>
            )
          })
        )}
      </AdminTable>
      <ListPagination
        meta={invoices.meta}
        path="/admin/invoices"
        params={{
          search: query.search,
          status: filter,
          user_id: query.user_id,
        }}
      />
    </>
  )
}
