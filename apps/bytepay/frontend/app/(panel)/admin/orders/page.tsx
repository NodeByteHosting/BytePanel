import type { Metadata } from 'next'
import Link from 'next/link'

import { listAdminOrders, requireAdmin } from '@/packages/core/lib/server/admin'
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
import { getFormatter, getTranslations } from 'next-intl/server'

import { FraudBadge } from './fraud-badge'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.orders')
  return { title: t('title') }
}

type Props = {
  searchParams: Promise<{
    search?: string
    user_id?: string
    filter?: string
    page?: string
  }>
}

export default async function AdminOrdersPage({ searchParams }: Props) {
  await requireAdmin('admin.orders.viewAny')
  const query = await searchParams
  const [orders, t, tCommon, format] = await Promise.all([
    listAdminOrders({
      search: query.search,
      user_id: parseId(query.user_id) ?? undefined,
      empty: query.filter === 'empty' || undefined,
      review: query.filter === 'review' || undefined,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.orders'),
    getTranslations('admin.common'),
    getFormatter(),
  ])

  return (
    <>
      <PageHeader title={t('title')} description={t('subtitle')} />
      <SearchBar
        path="/admin/orders"
        value={query.search}
        keep={{ user_id: query.user_id, filter: query.filter }}
      />
      <FilterTabs
        path="/admin/orders"
        param="filter"
        current={query.filter}
        options={[
          { value: undefined, label: t('withServices') },
          { value: 'review', label: t('fraud.needsReview') },
          { value: 'empty', label: t('empty') },
        ]}
      />

      <AdminTable
        head={[t('items'), tCommon('customer'), t('total'), tCommon('created')]}
      >
        {orders.data.length === 0 ? (
          <EmptyRow colSpan={4}>{tCommon('noResults')}</EmptyRow>
        ) : (
          orders.data.map((order) => (
            <AdminRow key={order.id}>
              <CellLink
                href={`/admin/orders/${order.id}`}
                sub={t('order', { id: order.id })}
              >
                {order.products.join(', ') || (
                  <span className="font-normal italic text-muted-foreground">
                    {t('noServices')}
                  </span>
                )}
                {order.fraud && (
                  <span className="ml-2 align-middle">
                    <FraudBadge fraud={order.fraud} />
                  </span>
                )}
              </CellLink>
              <Cell>
                {order.user ? (
                  <Link
                    href={`/admin/users/${order.user.id}`}
                    className="hover:text-primary hover:underline"
                  >
                    {order.user.name}
                  </Link>
                ) : (
                  tCommon('none')
                )}
              </Cell>
              <Cell className="whitespace-nowrap">
                <span className="font-medium tabular-nums">
                  {order.total.formatted}
                </span>
                <span className="ml-2 text-xs text-muted-foreground">
                  × {order.service_count}
                </span>
              </Cell>
              <Cell className="whitespace-nowrap text-muted-foreground">
                {order.created_at &&
                  format.dateTime(new Date(order.created_at), {
                    dateStyle: 'medium',
                    timeStyle: 'short',
                  })}
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={orders.meta}
        path="/admin/orders"
        params={{
          search: query.search,
          user_id: query.user_id,
          filter: query.filter,
        }}
      />
    </>
  )
}
