import type { AdminFraudSummary } from '@/packages/core/types/admin'
import { ShieldAlert, ShieldCheck, ShieldX } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

export async function FraudBadge({ fraud }: { fraud: AdminFraudSummary }) {
  const t = await getTranslations('admin.orders.fraud')

  const tone =
    fraud.decision === 'reject' ||
    fraud.decision === 'blacklist' ||
    fraud.status === 'REJECT'
      ? 'bad'
      : fraud.held
        ? 'review'
        : 'good'
  const Icon =
    tone === 'bad' ? ShieldX : tone === 'review' ? ShieldAlert : ShieldCheck
  const label = fraud.decision
    ? t(`decisions.${fraud.decision}`)
    : t(`statuses.${fraud.status}`)

  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium',
        tone === 'bad' && 'bg-destructive/10 text-destructive',
        tone === 'review' &&
          'bg-amber-500/10 text-amber-600 dark:text-amber-400',
        tone === 'good' &&
          'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
      )}
    >
      <Icon className="size-3" />
      {label}
      {fraud.score !== null && (
        <span className="tabular-nums opacity-70">· {fraud.score}</span>
      )}
    </span>
  )
}
