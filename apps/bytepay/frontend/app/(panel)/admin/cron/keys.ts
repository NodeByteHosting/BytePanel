import type { CronStatKey } from '@/packages/core/types/admin'

export const CRON_KEYS: CronStatKey[] = [
  'invoices_created',
  'invoice_charged',
  'services_suspended',
  'services_terminated',
  'tickets_closed',
]
