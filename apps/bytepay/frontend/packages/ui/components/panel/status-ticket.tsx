import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'
import type { TicketPriority, TicketStatus } from '@/packages/core/types/api'

const STATUS_TONES: Record<TicketStatus, string> = {
  open: 'border-primary/30 bg-primary/10 text-primary',
  replied: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  closed: 'border-border bg-muted/50 text-muted-foreground',
}

export function TicketStatusBadge({ status }: { status: TicketStatus }) {
  const t = useTranslations('tickets.status')
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-medium',
        STATUS_TONES[status]
      )}
    >
      <span className="size-1.5 rounded-full bg-current" aria-hidden />
      {t(status)}
    </span>
  )
}

export function TicketPriorityLabel({ priority }: { priority: TicketPriority }) {
  const t = useTranslations('tickets.priority')
  return (
    <span className={cn('text-xs font-medium', priority === 'high' ? 'text-destructive' : 'text-muted-foreground')}>
      {t(priority)}
    </span>
  )
}
