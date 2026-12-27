import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import {
  getAdminInvoice,
  getAdminInvoiceOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import type { TransactionStatus } from '@/packages/core/types/api'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { InvoiceStatusBadge } from '@/packages/ui/components/panel/status-badge'
import { Mail } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { ConfirmAction } from '../../_components/confirm-action'
import { deleteInvoiceAction, resendInvoiceAction } from '../../manage-actions'
import { InvoiceEditor } from '../invoice-editor'

import { CancelInvoiceButton } from './cancel-button'
import { PaymentForm } from './payment-form'
import { RefundInvoiceButton } from './refund-button'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  if (!id) return {}
  const invoice = await getAdminInvoice(id)
  return { title: invoice.number ?? `#${invoice.id}` }
}

export default async function AdminInvoicePage({ params }: Props) {
  await requireAdmin('admin.invoices.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [invoice, t, tCommon, tManage, tStatus, format] = await Promise.all([
    getAdminInvoice(id),
    getTranslations('admin.invoices'),
    getTranslations('admin.common'),
    getTranslations('admin.manage'),
    getTranslations('status.transaction'),
    getFormatter(),
  ])
  const options = invoice.can.update
    ? await getAdminInvoiceOptions(invoice.user?.id)
    : null
  const date = (value: string | null) =>
    value
      ? format.dateTime(new Date(value), { dateStyle: 'medium' })
      : tCommon('none')
  const pending = invoice.status === 'pending'

  return (
    <>
      <PageHeader
        back={{ href: '/admin/invoices', label: t('title') }}
        title={invoice.number ?? `#${invoice.id}`}
        badge={<InvoiceStatusBadge invoice={invoice} />}
        description={[
          `#${invoice.id}`,
          `${t('due')} ${date(invoice.due_at)}`,
        ].join(' · ')}
        actions={
          <>
            {pending && invoice.can.update && (
              <ConfirmAction
                action={resendInvoiceAction.bind(null, invoice.id)}
                label={tManage('resend')}
                icon={<Mail className="size-4" />}
                title={tManage('resendTitle')}
                description={tManage('resendConfirm')}
                confirm={tManage('resend')}
                success={tManage('resent')}
              />
            )}
            {pending && invoice.can.update && (
              <CancelInvoiceButton invoiceId={invoice.id} />
            )}
            {invoice.can.refund && (
              <RefundInvoiceButton invoiceId={invoice.id} />
            )}
            {invoice.can.delete && (
              <DeleteButton
                action={deleteInvoiceAction.bind(null, invoice.id)}
                title={tManage('deleteInvoiceTitle')}
                description={tManage('deleteInvoiceConfirm')}
                redirectTo="/admin/invoices"
              />
            )}
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <div className="space-y-6">
          <SectionCard
            title={
              invoice.user ? (
                <Link
                  href={`/admin/users/${invoice.user.id}`}
                  className="hover:text-primary hover:underline"
                >
                  {invoice.user.name}{' '}
                  <span className="font-normal text-muted-foreground">
                    · {invoice.user.email}
                  </span>
                </Link>
              ) : (
                invoice.issued_to.name
              )
            }
          >
            <table className="w-full text-sm">
              <tbody className="divide-y divide-border/40">
                {invoice.items.map((item) => (
                  <tr key={item.id}>
                    <td className="py-2.5 pr-4">
                      {item.service_id ? (
                        <Link
                          href={`/admin/services/${item.service_id}`}
                          className="hover:text-primary hover:underline"
                        >
                          {item.description}
                        </Link>
                      ) : (
                        item.description
                      )}
                      {item.quantity > 1 && (
                        <span className="text-muted-foreground">
                          {' '}
                          × {item.quantity}
                        </span>
                      )}
                    </td>
                    <td className="py-2.5 text-right tabular-nums">
                      {item.total.formatted}
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot className="border-t border-border/60">
                {invoice.totals.tax && (
                  <tr>
                    <td className="pt-3 text-muted-foreground">
                      {invoice.totals.tax.name}{' '}
                      {invoice.totals.tax.rate !== null &&
                        `(${invoice.totals.tax.rate}%)`}
                    </td>
                    <td className="pt-3 text-right tabular-nums">
                      {invoice.totals.tax.amount.formatted}
                    </td>
                  </tr>
                )}
                <tr>
                  <td className="pt-3 font-semibold">{t('total')}</td>
                  <td className="pt-3 text-right text-base font-bold tabular-nums">
                    {invoice.totals.total.formatted}
                  </td>
                </tr>
              </tfoot>
            </table>
          </SectionCard>

          <SectionCard title={t('transactions')}>
            {invoice.transactions_admin.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                {t('noTransactions')}
              </p>
            ) : (
              <ul className="divide-y divide-border/40">
                {invoice.transactions_admin.map((transaction) => (
                  <li
                    key={transaction.id}
                    className="flex flex-wrap items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
                  >
                    <div className="min-w-0 text-sm">
                      <p className="font-medium">{transaction.gateway}</p>
                      <p className="truncate text-xs text-muted-foreground">
                        {[
                          date(transaction.created_at),
                          transaction.reference,
                          transaction.fee &&
                            `${t('fee')} ${transaction.fee.formatted}`,
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </p>
                    </div>
                    <div className="text-right text-sm">
                      <p className="font-semibold tabular-nums">
                        {transaction.amount.formatted}
                      </p>
                      {transaction.status && (
                        <p className="text-xs text-muted-foreground">
                          {tStatus(transaction.status as TransactionStatus)}
                        </p>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </SectionCard>

          {options && (
            <SectionCard
              title={tManage('editInvoice')}
              description={pending ? undefined : tManage('itemsLocked')}
            >
              <InvoiceEditor
                key={JSON.stringify(invoice.edit)}
                options={options}
                invoice={invoice}
                locked={!pending}
              />
            </SectionCard>
          )}
        </div>

        {pending && invoice.can.add_payment && (
          <div>
            <SectionCard title={t('addPayment')}>
              <PaymentForm invoice={invoice} />
            </SectionCard>
          </div>
        )}
      </div>
    </>
  )
}
