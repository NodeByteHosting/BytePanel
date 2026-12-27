import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminServices,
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
import { ServicePrice } from '@/packages/ui/components/panel/billing'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { ServiceStatusBadge } from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import { Plus } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.services')
  return { title: t('title') }
}

const STATUSES = ['active', 'pending', 'suspended', 'cancelled'] as const

type Props = {
  searchParams: Promise<{
    search?: string
    status?: string
    user_id?: string
    page?: string
  }>
}

export default async function AdminServicesPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.services.viewAny')
  const query = await searchParams
  const status = STATUSES.find((value) => value === query.status)

  const [services, t, tCommon, tManage, tStatus, format] = await Promise.all([
    listAdminServices({
      search: query.search,
      status,
      user_id: parseId(query.user_id) ?? undefined,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.services'),
    getTranslations('admin.common'),
    getTranslations('admin.manage'),
    getTranslations('status.service'),
    getFormatter(),
  ])

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.services.create') && (
            <Button asChild className="rounded-full">
              <Link href="/admin/services/new">
                <Plus className="size-4" />
                {tManage('new')}
              </Link>
            </Button>
          )
        }
      />
      <SearchBar
        path="/admin/services"
        value={query.search}
        keep={{ status, user_id: query.user_id }}
      />
      <FilterTabs
        path="/admin/services"
        param="status"
        current={status}
        options={[
          { value: undefined, label: tCommon('all') },
          ...STATUSES.map((value) => ({ value, label: tStatus(value) })),
        ]}
      />

      <AdminTable
        head={[
          t('product'),
          tCommon('customer'),
          t('status'),
          t('price'),
          t('renews'),
        ]}
      >
        {services.data.length === 0 ? (
          <EmptyRow colSpan={5}>{tCommon('noResults')}</EmptyRow>
        ) : (
          services.data.map((service) => (
            <AdminRow key={service.id}>
              <CellLink
                href={`/admin/services/${service.id}`}
                sub={`#${service.id} · ${service.product.category?.name ?? service.product.name}`}
              >
                {service.label}
              </CellLink>
              <Cell>
                {service.user ? (
                  <Link
                    href={`/admin/users/${service.user.id}`}
                    className="hover:text-primary hover:underline"
                  >
                    {service.user.name}
                  </Link>
                ) : (
                  tCommon('none')
                )}
                {service.user && (
                  <div className="text-xs text-muted-foreground">
                    {service.user.email}
                  </div>
                )}
              </Cell>
              <Cell>
                <ServiceStatusBadge service={service} />
              </Cell>
              <Cell className="whitespace-nowrap">
                <ServicePrice service={service} />
              </Cell>
              <Cell className="whitespace-nowrap text-muted-foreground">
                {service.expires_at
                  ? format.dateTime(new Date(service.expires_at), {
                      dateStyle: 'medium',
                    })
                  : tCommon('none')}
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={services.meta}
        path="/admin/services"
        params={{ search: query.search, status, user_id: query.user_id }}
      />
    </>
  )
}
