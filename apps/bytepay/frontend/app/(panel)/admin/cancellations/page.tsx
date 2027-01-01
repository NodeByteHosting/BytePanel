import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminCancellations,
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
import { getFormatter, getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { WithdrawCancellationButton } from '../services/[id]/cancellation-controls'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.cancellations')
  return { title: t('title') }
}

const TYPES = ['end_of_period', 'immediate'] as const

type Props = {
  searchParams: Promise<{ search?: string; page?: string; type?: string }>
}

export default async function CancellationsPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.service_cancellations.viewAny')
  const query = await searchParams
  const type = TYPES.find((entry) => entry === query.type)
  const [cancellations, t, tCommon, format] = await Promise.all([
    listAdminCancellations({
      search: query.search,
      type,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.cancellations'),
    getTranslations('admin.common'),
    getFormatter(),
  ])
  const canWithdraw = can(admin, 'admin.service_cancellations.delete')
  const date = (value: string | null) =>
    value
      ? format.dateTime(new Date(value), { dateStyle: 'medium' })
      : tCommon('none')

  return (
    <>
      <PageHeader title={t('title')} description={t('subtitle')} />
      <SearchBar
        path="/admin/cancellations"
        value={query.search}
        keep={{ type }}
        placeholder={t('searchPlaceholder')}
      />
      <FilterTabs
        path="/admin/cancellations"
        param="type"
        current={type}
        options={[
          { value: undefined, label: tCommon('all') },
          ...TYPES.map((entry) => ({
            value: entry,
            label: t(`types.${entry}`),
          })),
        ]}
      />
      <AdminTable
        head={[
          t('service'),
          tCommon('customer'),
          t('when'),
          t('requested'),
          '',
        ]}
      >
        {cancellations.data.length === 0 ? (
          <EmptyRow colSpan={5}>
            {query.search || type ? tCommon('noResults') : t('empty')}
          </EmptyRow>
        ) : (
          cancellations.data.map((cancellation) => {
            const pending =
              cancellation.type === 'end_of_period' &&
              cancellation.service?.status !== 'cancelled'
            return (
              <AdminRow key={cancellation.id}>
                {cancellation.service ? (
                  <CellLink
                    href={`/admin/services/${cancellation.service.id}`}
                    sub={cancellation.reason ?? undefined}
                  >
                    {[cancellation.service.product, cancellation.service.plan]
                      .filter(Boolean)
                      .join(' · ')}{' '}
                    <span className="text-muted-foreground">
                      #{cancellation.service.id}
                    </span>
                  </CellLink>
                ) : (
                  <Cell>{tCommon('none')}</Cell>
                )}
                <Cell>
                  {cancellation.user ? (
                    <Link
                      href={`/admin/users/${cancellation.user.id}`}
                      className="hover:text-primary hover:underline"
                    >
                      {cancellation.user.name}
                    </Link>
                  ) : (
                    tCommon('none')
                  )}
                </Cell>
                <Cell className="whitespace-nowrap">
                  <span
                    className={cn(
                      'rounded-full px-2 py-0.5 text-xs font-medium',
                      pending
                        ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400'
                        : 'bg-muted text-muted-foreground'
                    )}
                  >
                    {pending
                      ? t('endsOn', {
                          date: date(cancellation.service?.expires_at ?? null),
                        })
                      : t('done')}
                  </span>
                </Cell>
                <Cell className="whitespace-nowrap text-muted-foreground">
                  {date(cancellation.created_at)}
                </Cell>
                <Cell className="text-right">
                  {pending && canWithdraw && (
                    <WithdrawCancellationButton
                      cancellationId={cancellation.id}
                      serviceId={cancellation.service?.id}
                    />
                  )}
                </Cell>
              </AdminRow>
            )
          })
        )}
      </AdminTable>
      <ListPagination
        meta={cancellations.meta}
        path="/admin/cancellations"
        params={{ search: query.search, type }}
      />
    </>
  )
}
