import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import { listAdminUsers, requireAdmin } from '@/packages/core/lib/server/admin'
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
import { ShieldCheck } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { NewUserDialog } from './new-user-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.users')
  return { title: t('title') }
}

type Props = {
  searchParams: Promise<{ search?: string; staff?: string; page?: string }>
}

export default async function AdminUsersPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.users.viewAny')
  const query = await searchParams
  const [users, t, tCommon, format] = await Promise.all([
    listAdminUsers({
      search: query.search,
      staff: query.staff === '1' || undefined,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.users'),
    getTranslations('admin.common'),
    getFormatter(),
  ])

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.users.create') && (
            <NewUserDialog />
          )
        }
      />
      <SearchBar
        path="/admin/users"
        value={query.search}
        keep={{ staff: query.staff }}
      />
      <FilterTabs
        path="/admin/users"
        param="staff"
        current={query.staff}
        options={[
          { value: undefined, label: tCommon('all') },
          { value: '1', label: t('staffOnly') },
        ]}
      />

      <AdminTable
        head={[
          tCommon('customer'),
          t('role'),
          t('services'),
          t('verified'),
          tCommon('created'),
        ]}
      >
        {users.data.length === 0 ? (
          <EmptyRow colSpan={5}>{tCommon('noResults')}</EmptyRow>
        ) : (
          users.data.map((user) => (
            <AdminRow key={user.id}>
              <CellLink
                href={`/admin/users/${user.id}`}
                sub={`#${user.id} · ${user.email}`}
              >
                {user.name}
              </CellLink>
              <Cell>
                {user.role ? (
                  <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">
                    <ShieldCheck className="size-3" />
                    {user.role}
                  </span>
                ) : (
                  <span className="text-muted-foreground">
                    {tCommon('none')}
                  </span>
                )}
              </Cell>
              <Cell className="tabular-nums">{user.active_services_count}</Cell>
              <Cell>
                <span
                  className={
                    user.email_verified
                      ? 'text-emerald-600 dark:text-emerald-400'
                      : 'text-muted-foreground'
                  }
                >
                  {user.email_verified ? t('verified') : t('unverified')}
                </span>
                {user.two_factor_enabled && (
                  <span className="ml-2 text-xs text-muted-foreground">
                    {t('twoFactor')}
                  </span>
                )}
              </Cell>
              <Cell className="whitespace-nowrap text-muted-foreground">
                {user.created_at &&
                  format.dateTime(new Date(user.created_at), {
                    dateStyle: 'medium',
                  })}
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={users.meta}
        path="/admin/users"
        params={{ search: query.search, staff: query.staff }}
      />
    </>
  )
}
