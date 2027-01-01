'use client'

import type { AdminRefundSummary } from '@/packages/core/types/admin'
import { toast } from 'sonner'

type Translate = (key: string, values?: Record<string, string | number>) => string

export function showRefundSummary(summary: AdminRefundSummary, t: Translate) {
  const lines = [
    summary.credit_clawback &&
      t('clawback', {
        removed: summary.credit_clawback.removed,
        purchased: summary.credit_clawback.purchased,
      }),
    ...summary.manual.map(
      (item) =>
        `${item.invoice_id ? `#${item.invoice_id} ` : ''}${item.amount} (${item.method})${item.reason ? `: ${item.reason}` : ''}`
    ),
  ].filter(Boolean)

  if (summary.manual.length > 0) {
    toast.warning(
      [
        summary.refunded.length > 0 &&
          t('done', { count: summary.refunded.length }),
        t('manual', { count: summary.manual.length }),
      ]
        .filter(Boolean)
        .join(' '),
      { description: lines.join('\n'), duration: 15000 }
    )
    return
  }

  if (summary.refunded.length === 0) {
    toast.success(t('nothing'))
    return
  }

  toast.success(t('done', { count: summary.refunded.length }), {
    description: lines.join('\n') || undefined,
  })
}
