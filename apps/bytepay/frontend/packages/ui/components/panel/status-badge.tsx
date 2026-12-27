import type {
  InvoiceSummary,
  ServiceSummary,
  TransactionStatus,
} from '@/packages/core/types/api'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

type Tone = 'success' | 'warning' | 'danger' | 'muted' | 'info'

const TONES: Record<Tone, string> = {
  success:
    'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  warning:
    'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
  danger: 'border-destructive/30 bg-destructive/10 text-destructive',
  muted: 'border-border bg-muted/50 text-muted-foreground',
  info: 'border-primary/30 bg-primary/10 text-primary',
}

function Pill({ tone, children }: { tone: Tone; children: React.ReactNode }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-medium',
        TONES[tone]
      )}
    >
      <span className="size-1.5 rounded-full bg-current" aria-hidden />
      {children}
    </span>
  )
}

export function ServiceStatusBadge({
  service,
}: {
  service: Pick<ServiceSummary, 'status' | 'cancellation_pending'>
}) {
  const t = useTranslations('status.service')

  if (service.cancellation_pending)
    return <Pill tone="warning">{t('cancellationPending')}</Pill>

  const tone: Record<ServiceSummary['status'], Tone> = {
    active: 'success',
    pending: 'info',
    suspended: 'danger',
    cancelled: 'muted',
  }
  return <Pill tone={tone[service.status]}>{t(service.status)}</Pill>
}

export function InvoiceStatusBadge({
  invoice,
}: {
  invoice: Pick<InvoiceSummary, 'status' | 'payment_processing'>
}) {
  const t = useTranslations('status.invoice')

  if (invoice.payment_processing)
    return <Pill tone="info">{t('processing')}</Pill>

  const tone: Record<InvoiceSummary['status'], Tone> = {
    paid: 'success',
    pending: 'warning',
    cancelled: 'muted',
  }
  return <Pill tone={tone[invoice.status]}>{t(invoice.status)}</Pill>
}

export function TransactionStatusBadge({
  status,
}: {
  status: TransactionStatus
}) {
  const t = useTranslations('status.transaction')
  const tone: Record<TransactionStatus, Tone> = {
    succeeded: 'success',
    processing: 'info',
    failed: 'danger',
    refunded: 'muted',
  }
  return <Pill tone={tone[status]}>{t(status)}</Pill>
}

export type ContentStatus = 'published' | 'scheduled' | 'draft'

export function contentStatus(
  active: boolean,
  publishedAt: string | null,
  publishWhenUnset = false
): ContentStatus {
  if (!active || (!publishedAt && !publishWhenUnset)) return 'draft'
  return publishedAt && new Date(publishedAt).getTime() > Date.now()
    ? 'scheduled'
    : 'published'
}

export function ContentStatusBadge({ status }: { status: ContentStatus }) {
  const t = useTranslations('admin.content.status')
  const tone: Record<ContentStatus, Tone> = {
    published: 'success',
    scheduled: 'info',
    draft: 'muted',
  }
  return <Pill tone={tone[status]}>{t(status)}</Pill>
}
