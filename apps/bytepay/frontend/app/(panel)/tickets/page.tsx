import type { Metadata } from 'next'
import Link from 'next/link'

import { listTickets, parseId } from '@/packages/core/lib/server/client-area'
import type { TicketStatus } from '@/packages/core/types/api'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import {
  TicketPriorityLabel,
  TicketStatusBadge,
} from '@/packages/ui/components/panel/status-ticket'
import { Button } from '@/packages/ui/components/ui/button'
import { ChevronRight, LifeBuoy, Plus } from 'lucide-react'
import { getFormatter, getNow, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('tickets')
  return { title: t('title') }
}

const STATUSES: TicketStatus[] = ['open', 'replied', 'closed']

export default async function TicketsPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string; page?: string }>
}) {
  const params = await searchParams
  const status = STATUSES.includes(params.status as TicketStatus)
    ? (params.status as TicketStatus)
    : undefined
  const page = parseId(params.page) ?? 1

  const [tickets, t, format, now] = await Promise.all([
    listTickets({ status, page }),
    getTranslations(),
    getFormatter(),
    getNow(),
  ])

  const newTicket = (
    <Button asChild className="rounded-full">
      <Link href="/tickets/new">
        <Plus />
        {t('tickets.new')}
      </Link>
    </Button>
  )

  return (
    <div className="mx-auto max-w-6xl space-y-6">
      <PageHeader
        title={t('tickets.title')}
        description={t('tickets.subtitle')}
        actions={newTicket}
      />

      <FilterTabs
        path="/tickets"
        param="status"
        current={status}
        options={[
          { value: undefined, label: t('common.all') },
          ...STATUSES.map((value) => ({
            value,
            label: t(`tickets.status.${value}`),
          })),
        ]}
      />

      {tickets.data.length === 0 ? (
        <EmptyState
          icon={LifeBuoy}
          title={t('tickets.empty')}
          action={!status && newTicket}
        />
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {tickets.data.map((ticket) => (
            <li key={ticket.id}>
              <Link
                href={`/tickets/${ticket.id}`}
                className="flex items-center gap-4 px-4 py-3.5 transition-colors hover:bg-muted/40"
              >
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{ticket.subject}</p>
                  <p className="truncate text-sm text-muted-foreground">
                    #{ticket.id}
                    {ticket.department && ` · ${ticket.department}`}
                    {ticket.service && ` · ${ticket.service.label}`}
                    {' · '}
                    {t('tickets.updated', {
                      time: format.relativeTime(
                        new Date(ticket.last_reply_at),
                        now
                      ),
                    })}
                  </p>
                </div>
                <span className="hidden sm:block">
                  <TicketPriorityLabel priority={ticket.priority} />
                </span>
                <TicketStatusBadge status={ticket.status} />
                <ChevronRight className="hidden size-4 text-muted-foreground md:block" />
              </Link>
            </li>
          ))}
        </ul>
      )}

      <ListPagination meta={tickets.meta} path="/tickets" params={{ status }} />
    </div>
  )
}
