import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminAffiliates,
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
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getFormatter, getTranslations } from 'next-intl/server'

import { NewAffiliateDialog } from './affiliate-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.affiliates')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ search?: string; page?: string }> }

export default async function AffiliatesAdminPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.affiliates.view')
  const query = await searchParams
  const [affiliates, t, tCommon, format] = await Promise.all([
    listAdminAffiliates({
      search: query.search,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.affiliates'),
    getTranslations('admin.common'),
    getFormatter(),
  ])

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle', { percent: affiliates.default_reward })}
        actions={
          can(admin, 'admin.affiliates.create') && (
            <NewAffiliateDialog defaultReward={affiliates.default_reward} />
          )
        }
      />
      <SearchBar
        path="/admin/affiliates"
        value={query.search}
        placeholder={t('searchPlaceholder')}
      />
      <AdminTable
        head={[
          t('code'),
          tCommon('customer'),
          t('reward'),
          t('visitors'),
          t('signups'),
          t('orders'),
        ]}
      >
        {affiliates.data.length === 0 ? (
          <EmptyRow colSpan={6}>
            {query.search ? tCommon('noResults') : t('empty')}
          </EmptyRow>
        ) : (
          affiliates.data.map((affiliate) => (
            <AdminRow
              key={affiliate.id}
              className={affiliate.enabled ? undefined : 'opacity-60'}
            >
              <CellLink
                href={`/admin/affiliates/${affiliate.id}`}
                sub={affiliate.enabled ? undefined : t('disabled')}
              >
                <span className="font-mono">{affiliate.code}</span>
              </CellLink>
              <Cell>
                {affiliate.user ? (
                  <Link
                    href={`/admin/users/${affiliate.user.id}`}
                    className="hover:text-primary hover:underline"
                  >
                    {affiliate.user.name}
                  </Link>
                ) : (
                  tCommon('none')
                )}
              </Cell>
              <Cell className="whitespace-nowrap tabular-nums">
                {affiliate.effective_reward}%
                {affiliate.reward === null && (
                  <span className="ml-1 text-xs text-muted-foreground">
                    {t('default')}
                  </span>
                )}
              </Cell>
              <Cell className="tabular-nums">
                {format.number(affiliate.visitors)}
              </Cell>
              <Cell className="tabular-nums">
                {format.number(affiliate.signups)}
              </Cell>
              <Cell className="tabular-nums">
                {format.number(affiliate.orders)}
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={affiliates.meta}
        path="/admin/affiliates"
        params={{ search: query.search }}
      />
    </>
  )
}
