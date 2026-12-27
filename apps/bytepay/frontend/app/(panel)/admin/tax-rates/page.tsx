import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminTaxRates,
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
import { Info } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { deleteTaxRateAction } from '../config-actions'
import { TaxRateDialog } from './tax-rate-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.taxRates')
  return { title: t('title') }
}

export default async function AdminTaxRatesPage() {
  const admin = await requireAdmin('admin.tax_rates.viewAny')
  const [data, t] = await Promise.all([
    getAdminTaxRates(),
    getTranslations('admin.taxRates'),
  ])
  const used = data.tax_rates.map((rate) => rate.country)
  const canUpdate = can(admin, 'admin.tax_rates.update')
  const canDelete = can(admin, 'admin.tax_rates.delete')

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.tax_rates.create') && (
            <TaxRateDialog
              taxRate={null}
              countries={data.countries}
              used={used}
            />
          )
        }
      />

      <div className="flex items-start gap-3 rounded-xl border border-border/60 bg-card/60 px-4 py-3 text-sm">
        <Info className="mt-0.5 size-4 shrink-0 text-primary" />
        <p>
          {data.enabled
            ? t('enabled', {
                type: data.type === 'inclusive' ? 'inclusive' : 'exclusive',
              })
            : t('disabled')}
        </p>
      </div>

      <AdminTable
        head={[
          t('country'),
          t('name'),
          t('rate'),
          <span key="actions" className="sr-only">
            {t('actions')}
          </span>,
        ]}
      >
        {data.tax_rates.length === 0 ? (
          <EmptyRow colSpan={4}>{t('empty')}</EmptyRow>
        ) : (
          data.tax_rates.map((rate) => (
            <AdminRow key={rate.id}>
              <Cell>
                <p className="font-medium">{rate.country_name}</p>
                {rate.country !== 'all' && (
                  <p className="font-mono text-xs text-muted-foreground">
                    {rate.country}
                  </p>
                )}
              </Cell>
              <Cell>{rate.name}</Cell>
              <Cell className="font-medium tabular-nums">{rate.rate}%</Cell>
              <Cell>
                <div className="flex justify-end gap-1">
                  {canUpdate && (
                    <TaxRateDialog
                      taxRate={rate}
                      countries={data.countries}
                      used={used}
                    />
                  )}
                  {canDelete && (
                    <DeleteButton
                      compact
                      action={deleteTaxRateAction.bind(null, rate.id)}
                      title={t('deleteTitle', { name: rate.country_name })}
                      description={t('deleteConfirm')}
                    />
                  )}
                </div>
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
    </>
  )
}
