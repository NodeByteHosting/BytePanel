import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import {
  getInvoice,
  getPaymentOptions,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { Logo } from '@/packages/ui/components/logo'
import { InvoiceTitle } from '@/packages/ui/components/panel/billing'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { PayDialog } from '@/packages/ui/components/panel/payments/pay-dialog'
import { PaymentReturn } from '@/packages/ui/components/panel/payments/payment-return'
import {
  InvoiceStatusBadge,
  TransactionStatusBadge,
} from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import { Download } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

type Props = {
  params: Promise<{ id: string }>
  searchParams: Promise<{
    payment?: string
    payment_intent?: string
    token?: string
    redirect_status?: string
    pay?: string
    review?: string
  }>
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  if (!id) return {}
  const [invoice, t] = await Promise.all([
    getInvoice(id),
    getTranslations('invoices'),
  ])
  return {
    title: invoice.number
      ? t('number', { number: invoice.number })
      : t('number', { number: invoice.id }),
  }
}

export default async function InvoicePage({ params, searchParams }: Props) {
  const id = parseId((await params).id)
  if (!id) notFound()

  const [invoice, t, format] = await Promise.all([
    getInvoice(id),
    getTranslations(),
    getFormatter(),
  ])
  const date = (value: string) =>
    format.dateTime(new Date(value), { dateStyle: 'long' })
  const showRemaining =
    invoice.status === 'pending' &&
    invoice.remaining.amount !== invoice.total.amount

  const query = await searchParams
  const returning = query.payment === 'return' && invoice.status === 'pending'
  const options =
    invoice.status === 'pending' && !returning
      ? await getPaymentOptions(invoice.id)
      : null

  return (
    <div className="mx-auto max-w-4xl space-y-6">
      <PageHeader
        back={{ href: '/invoices', label: t('invoices.title') }}
        title={<InvoiceTitle invoice={invoice} />}
        badge={<InvoiceStatusBadge invoice={invoice} />}
        actions={
          <>
            {options?.payable && (
              <PayDialog
                invoiceId={invoice.id}
                amount={invoice.remaining.formatted}
                options={options}
                defaultOpen={query.pay === '1'}
              />
            )}
            <Button asChild variant="outline" className="rounded-full">
              <a href={`/invoices/${invoice.id}/pdf`} download>
                <Download />
                {t('invoices.detail.downloadPdf')}
              </a>
            </Button>
          </>
        }
      />

      {query.review === '1' && invoice.status !== 'cancelled' && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-4 text-sm">
          <p className="font-medium">{t('invoices.detail.underReview')}</p>
          <p className="mt-1 text-muted-foreground">
            {t('invoices.detail.underReviewHint')}
          </p>
        </div>
      )}

      {returning && (
        <PaymentReturn
          invoiceId={invoice.id}
          reference={query.payment_intent ?? query.token ?? null}
          failed={query.redirect_status === 'failed'}
        />
      )}

      <article className="overflow-hidden rounded-xl border border-border/60 bg-card/60">
        <header className="flex flex-col gap-6 border-b border-border/60 p-6 sm:flex-row sm:items-start sm:justify-between sm:p-8">
          <div className="flex items-center gap-3">
            <Logo size={40} />
            <div>
              <p className="text-lg font-bold">
                <InvoiceTitle invoice={invoice} />
              </p>
              <p className="text-sm text-muted-foreground">
                {t('invoices.detail.issued')} {date(invoice.created_at)}
                {invoice.due_at && (
                  <>
                    {' · '}
                    {t('invoices.detail.due')} {date(invoice.due_at)}
                  </>
                )}
              </p>
            </div>
          </div>
          <div className="text-left sm:text-right">
            <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
              {invoice.status === 'pending'
                ? t('invoices.detail.remaining')
                : t('invoices.detail.total')}
            </p>
            <p className="text-3xl font-bold tabular-nums">
              {invoice.status === 'pending'
                ? invoice.remaining.formatted
                : invoice.total.formatted}
            </p>
          </div>
        </header>

        <div className="grid gap-6 border-b border-border/60 p-6 sm:grid-cols-2 sm:p-8">
          <div className="space-y-1">
            <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
              {t('invoices.detail.issuedTo')}
            </p>
            <p className="font-medium">{invoice.issued_to.name}</p>
            {invoice.issued_to.lines.map((line, index) => (
              <p key={index} className="text-sm text-muted-foreground">
                {line}
              </p>
            ))}
          </div>
          {invoice.bill_to && (
            <div className="space-y-1 sm:text-right">
              <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                {t('invoices.detail.billTo')}
              </p>
              <p className="whitespace-pre-line text-sm text-muted-foreground">
                {invoice.bill_to}
              </p>
            </div>
          )}
        </div>

        <div className="overflow-x-auto">
          <table className="w-full min-w-[32rem] text-sm">
            <thead>
              <tr className="border-b border-border/60 text-xs uppercase tracking-wide text-muted-foreground">
                <th className="px-6 py-3 text-left font-medium sm:px-8">
                  {t('invoices.detail.item')}
                </th>
                <th className="px-4 py-3 text-right font-medium">
                  {t('invoices.detail.unitPrice')}
                </th>
                <th className="px-4 py-3 text-right font-medium">
                  {t('invoices.detail.quantity')}
                </th>
                <th className="px-6 py-3 text-right font-medium sm:px-8">
                  {t('invoices.detail.amount')}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/60">
              {invoice.items.map((item) => (
                <tr key={item.id}>
                  <td className="px-6 py-3.5 sm:px-8">
                    {item.service_id ? (
                      <Link
                        href={`/services/${item.service_id}`}
                        className="hover:text-primary hover:underline"
                      >
                        {item.description}
                      </Link>
                    ) : (
                      item.description
                    )}
                  </td>
                  <td className="px-4 py-3.5 text-right tabular-nums text-muted-foreground">
                    {item.price.formatted}
                  </td>
                  <td className="px-4 py-3.5 text-right tabular-nums text-muted-foreground">
                    {item.quantity}
                  </td>
                  <td className="px-6 py-3.5 text-right font-medium tabular-nums sm:px-8">
                    {item.total.formatted}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <div className="flex justify-end border-t border-border/60 p-6 sm:p-8">
          <dl className="w-full max-w-xs space-y-2 text-sm">
            {invoice.totals.tax && (
              <>
                <div className="flex justify-between text-muted-foreground">
                  <dt>{t('invoices.detail.subtotal')}</dt>
                  <dd className="tabular-nums">
                    {invoice.totals.subtotal.formatted}
                  </dd>
                </div>
                <div className="flex justify-between text-muted-foreground">
                  <dt>
                    {t('invoices.detail.tax', {
                      name: invoice.totals.tax.name ?? '',
                      rate: invoice.totals.tax.rate ?? 0,
                    })}
                  </dt>
                  <dd className="tabular-nums">
                    {invoice.totals.tax.amount.formatted}
                  </dd>
                </div>
              </>
            )}
            <div className="flex justify-between border-t border-border/60 pt-2 text-base font-semibold">
              <dt>{t('invoices.detail.total')}</dt>
              <dd className="tabular-nums">{invoice.totals.total.formatted}</dd>
            </div>
            {showRemaining && (
              <div className="flex justify-between font-semibold text-primary">
                <dt>{t('invoices.detail.remaining')}</dt>
                <dd className="tabular-nums">{invoice.remaining.formatted}</dd>
              </div>
            )}
          </dl>
        </div>
      </article>

      {invoice.transactions.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">
            {t('invoices.detail.transactions')}
          </h2>
          <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
            {invoice.transactions.map((transaction) => (
              <li
                key={transaction.id}
                className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3.5 text-sm"
              >
                <div className="min-w-0 flex-1">
                  <p className="font-medium">
                    {transaction.paid_with_credits
                      ? t('invoices.detail.paidWithCredits')
                      : (transaction.gateway ??
                        t('invoices.detail.manualPayment'))}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">
                    {format.dateTime(new Date(transaction.created_at), {
                      dateStyle: 'medium',
                      timeStyle: 'short',
                    })}
                    {transaction.transaction_id && (
                      <>
                        {' '}
                        ·{' '}
                        <span className="font-mono">
                          {transaction.transaction_id}
                        </span>
                      </>
                    )}
                  </p>
                </div>
                <span className="font-semibold tabular-nums">
                  {transaction.amount.formatted}
                </span>
                <TransactionStatusBadge status={transaction.status} />
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  )
}
