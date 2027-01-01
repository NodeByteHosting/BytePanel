import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminFreeTrialOptions,
  getAdminFreeTrials,
  listAdminFreeTrialUsages,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import {
  AdminRow,
  AdminTable,
  Cell,
  EmptyRow,
} from '@/packages/ui/components/admin/admin-table'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { SearchBar } from '@/packages/ui/components/admin/search-bar'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Gift, Link2, UserRound } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { deleteFreeTrialAction } from '../content-actions'
import { TrialDialog } from './trial-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.freeTrials')
  return { title: t('title') }
}

type Props = {
  searchParams: Promise<{
    view?: string
    search?: string
    page?: string
    trial?: string
  }>
}

export default async function FreeTrialsAdminPage({ searchParams }: Props) {
  const admin = await requireAdmin('extensions.Others.FreeTrial.view')
  const query = await searchParams
  const view = query.view === 'activations' ? 'activations' : undefined
  const [t, tCommon] = await Promise.all([
    getTranslations('admin.freeTrials'),
    getTranslations('admin.common'),
  ])

  return (
    <>
      <PageHeader title={t('title')} description={t('subtitle')} />
      <FilterTabs
        path="/admin/free-trials"
        param="view"
        current={view}
        options={[
          { value: undefined, label: t('trials') },
          { value: 'activations', label: t('activations') },
        ]}
      />
      {view ? (
        <Activations query={query} />
      ) : (
        <Trials
          canCreate={can(admin, 'extensions.Others.FreeTrial.create')}
          canEdit={can(admin, 'extensions.Others.FreeTrial.update')}
          canDelete={can(admin, 'extensions.Others.FreeTrial.delete')}
          emptyLabel={t('empty')}
          noneLabel={tCommon('none')}
        />
      )}
    </>
  )
}

async function Trials({
  canCreate,
  canEdit,
  canDelete,
  emptyLabel,
  noneLabel,
}: {
  canCreate: boolean
  canEdit: boolean
  canDelete: boolean
  emptyLabel: string
  noneLabel: string
}) {
  const [trials, options, t] = await Promise.all([
    getAdminFreeTrials(),
    getAdminFreeTrialOptions(),
    getTranslations('admin.freeTrials'),
  ])

  return (
    <div className="grid gap-4">
      {canCreate && (
        <div className="flex justify-end">
          <TrialDialog trial={null} options={options} />
        </div>
      )}
      {trials.length === 0 ? (
        <EmptyState icon={Gift} title={emptyLabel} />
      ) : (
        <ul className="grid gap-3 md:grid-cols-2">
          {trials.map((trial) => (
            <li
              key={trial.id}
              className={cn(
                'grid gap-3 rounded-2xl border border-border/60 bg-card/60 p-4',
                !trial.enabled && 'opacity-60'
              )}
            >
              <div className="flex items-start gap-3">
                <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <Gift className="size-5" />
                </span>
                <div className="min-w-0 flex-1">
                  <p className="truncate font-semibold">{trial.name}</p>
                  <p className="truncate text-sm text-muted-foreground">
                    {trial.product?.name ?? noneLabel}
                    {trial.plan ? ` · ${trial.plan.name}` : ''}
                  </p>
                </div>
                <div className="flex shrink-0 gap-1">
                  {canEdit && <TrialDialog trial={trial} options={options} />}
                  {canDelete && (
                    <DeleteButton
                      compact
                      action={deleteFreeTrialAction.bind(null, trial.id)}
                      title={t('deleteTitle', { name: trial.name })}
                      description={t('deleteConfirm')}
                    />
                  )}
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5 text-xs">
                <span className="rounded-full bg-muted px-2.5 py-1">
                  {t(`lengths.${trial.duration_unit}`, {
                    count: trial.duration,
                  })}
                </span>
                <span className="rounded-full bg-muted px-2.5 py-1">
                  {trial.stock === null
                    ? t('activeUnlimited', { count: trial.active_count })
                    : t('activeOf', {
                        count: trial.active_count,
                        stock: trial.stock,
                      })}
                </span>
                <span className="rounded-full bg-muted px-2.5 py-1">
                  {t('claims', { count: trial.usages_count })}
                </span>
                {trial.activation_method === 'manual' && (
                  <span className="rounded-full bg-amber-500/10 px-2.5 py-1 text-amber-600 dark:text-amber-400">
                    {t('manual')}
                  </span>
                )}
                {trial.show_to_guests && (
                  <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-1 text-primary">
                    <UserRound className="size-3" />
                    {t('guests')}
                  </span>
                )}
              </div>
              {trial.slug && (
                <Link
                  href={`/free-trial/${trial.slug}`}
                  target="_blank"
                  className="inline-flex items-center gap-1.5 truncate font-mono text-xs text-muted-foreground hover:text-primary"
                >
                  <Link2 className="size-3.5 shrink-0" />
                  /free-trial/{trial.slug}
                </Link>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

async function Activations({
  query,
}: {
  query: { search?: string; page?: string; trial?: string }
}) {
  const trial = parseId(query.trial)
  const [usages, t, tCommon, format] = await Promise.all([
    listAdminFreeTrialUsages({
      search: query.search,
      trial: trial ?? undefined,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.freeTrials'),
    getTranslations('admin.common'),
    getFormatter(),
  ])
  const date = (value: string) =>
    format.dateTime(new Date(value), {
      dateStyle: 'medium',
      timeStyle: 'short',
    })

  return (
    <>
      <SearchBar
        path="/admin/free-trials"
        value={query.search}
        keep={{ view: 'activations', trial: query.trial }}
        placeholder={t('searchPlaceholder')}
      />
      <AdminTable
        head={[
          tCommon('customer'),
          t('trial'),
          t('service'),
          t('activated'),
          t('expires'),
        ]}
      >
        {usages.data.length === 0 ? (
          <EmptyRow colSpan={5}>{t('noActivations')}</EmptyRow>
        ) : (
          usages.data.map((usage) => (
            <AdminRow key={usage.id}>
              <Cell>
                {usage.user ? (
                  <Link
                    href={`/admin/users/${usage.user.id}`}
                    className="hover:text-primary hover:underline"
                  >
                    {usage.user.name}
                  </Link>
                ) : (
                  tCommon('none')
                )}
                {usage.ip_address && (
                  <span className="block font-mono text-xs text-muted-foreground">
                    {usage.ip_address}
                  </span>
                )}
              </Cell>
              <Cell>{usage.trial?.name ?? tCommon('none')}</Cell>
              <Cell>
                {usage.service ? (
                  <Link
                    href={`/admin/services/${usage.service.id}`}
                    className="hover:text-primary hover:underline"
                  >
                    #{usage.service.id}
                    <span className="ml-1.5 text-xs capitalize text-muted-foreground">
                      {usage.service.status}
                    </span>
                  </Link>
                ) : (
                  tCommon('none')
                )}
              </Cell>
              <Cell className="whitespace-nowrap text-muted-foreground">
                {date(usage.activated_at)}
              </Cell>
              <Cell className="whitespace-nowrap text-muted-foreground">
                {date(usage.expires_at)}
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={usages.meta}
        path="/admin/free-trials"
        params={{
          view: 'activations',
          search: query.search,
          trial: query.trial,
        }}
      />
    </>
  )
}
