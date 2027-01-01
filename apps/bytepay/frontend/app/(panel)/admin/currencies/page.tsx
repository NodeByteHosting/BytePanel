import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminCurrencies,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import {
  AdminRow,
  AdminTable,
  Cell,
  EmptyRow,
} from '@/packages/ui/components/admin/admin-table'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { deleteCurrencyAction } from '../config-actions'
import { CurrencyDialog } from './currency-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.currencies')
  return { title: t('title') }
}

export default async function AdminCurrenciesPage() {
  const admin = await requireAdmin('admin.currencies.viewAny')
  const [data, t] = await Promise.all([
    getAdminCurrencies(),
    getTranslations('admin.currencies'),
  ])
  const canUpdate = can(admin, 'admin.currencies.update')
  const canDelete = can(admin, 'admin.currencies.delete')

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.currencies.create') && (
            <CurrencyDialog currency={null} formats={data.formats} />
          )
        }
      />

      <AdminTable
        head={[
          t('currency'),
          t('example'),
          t('services'),
          <span key="actions" className="sr-only">
            {t('actions')}
          </span>,
        ]}
      >
        {data.currencies.length === 0 ? (
          <EmptyRow colSpan={4}>{t('empty')}</EmptyRow>
        ) : (
          data.currencies.map((currency) => (
            <AdminRow key={currency.code}>
              <Cell>
                <p className="flex items-center gap-2 font-medium">
                  <span className="font-mono">{currency.code}</span>
                  {currency.default && (
                    <span className="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">
                      {t('default')}
                    </span>
                  )}
                </p>
                <p className="text-xs text-muted-foreground">{currency.name}</p>
              </Cell>
              <Cell className="font-medium tabular-nums">
                {currency.example}
              </Cell>
              <Cell className="tabular-nums">{currency.services_count}</Cell>
              <Cell>
                <div className="flex justify-end gap-1">
                  {canUpdate && (
                    <CurrencyDialog
                      currency={currency}
                      formats={data.formats}
                    />
                  )}
                  {canDelete && !currency.default && (
                    <DeleteButton
                      compact
                      action={deleteCurrencyAction.bind(null, currency.code)}
                      title={t('deleteTitle', { code: currency.code })}
                      description={t('deleteConfirm')}
                    />
                  )}
                </div>
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <p className="text-xs text-muted-foreground">
        {t('defaultHint', { code: data.default_currency })}
      </p>
    </>
  )
}
