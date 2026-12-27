import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminTickets,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import {
  AdminRow,
  AdminTable,
  Cell,
  CellLink,
  EmptyRow,
} from '@/packages/ui/components/admin/admin-table'
import { SearchBar } from '@/packages/ui/components/admin/search-bar'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import {
  TicketPriorityLabel,
  TicketStatusBadge,
} from '@/packages/ui/components/panel/status-ticket'
import { Button } from '@/packages/ui/components/ui/button'
import { Plus } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.tickets')
  return { title: t('title') }
}

const STATUSES = ['open', 'replied', 'closed'] as const
const ASSIGNED = ['me', 'none'] as const

type Props = {
  searchParams: Promise<{
    search?: string
    status?: string
    assigned?: string
    user_id?: string
    page?: string
  }>
}

export default async function AdminTicketsPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.tickets.viewAny')
  const query = await searchParams
  const status = STATUSES.find((value) => value === query.status)
  const assigned = ASSIGNED.find((value) => value === query.assigned)
  const tab = assigned ? `assigned:${assigned}` : status

  const [tickets, t, tCommon, tManage, tStatus, format] = await Promise.all([
    listAdminTickets({
      search: query.search,
      status,
      assigned,
      user_id: parseId(query.user_id) ?? undefined,
      page: parseId(query.page) ?? 1,
    }),
    getTranslations('admin.tickets'),
    getTranslations('admin.common'),
    getTranslations('admin.manage'),
    getTranslations('tickets.status'),
    getFormatter(),
  ])

  const tabs = [
    { href: '/admin/tickets', key: undefined, label: tCommon('all') },
    ...STATUSES.map((value) => ({
      href: `/admin/tickets?status=${value}`,
      key: value,
      label: tStatus(value),
    })),
    {
      href: '/admin/tickets?assigned=me',
      key: 'assigned:me',
      label: t('assignedToMe'),
    },
    {
      href: '/admin/tickets?assigned=none',
      key: 'assigned:none',
      label: t('unassigned'),
    },
  ]

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.tickets.create') && (
            <Button asChild className="rounded-full">
              <Link href="/admin/tickets/new">
                <Plus className="size-4" />
                {tManage('new')}
              </Link>
            </Button>
          )
        }
      />
      <SearchBar
        path="/admin/tickets"
        value={query.search}
        keep={{ status, assigned, user_id: query.user_id }}
      />
      <nav className="-mb-px flex gap-1 overflow-x-auto border-b border-border/60">
        {tabs.map((item) => (
          <Link
            key={item.href}
            href={item.href}
            aria-current={item.key === tab ? 'page' : undefined}
            className={
              item.key === tab
                ? 'whitespace-nowrap border-b-2 border-primary px-3 py-2 text-sm font-medium text-foreground'
                : 'whitespace-nowrap border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted-foreground hover:border-border hover:text-foreground'
            }
          >
            {item.label}
          </Link>
        ))}
      </nav>

      <AdminTable
        head={[
          t('title'),
          tCommon('customer'),
          t('priority'),
          t('assignee'),
          t('lastReply'),
        ]}
      >
        {tickets.data.length === 0 ? (
          <EmptyRow colSpan={5}>{tCommon('noResults')}</EmptyRow>
        ) : (
          tickets.data.map((ticket) => (
            <AdminRow key={ticket.id}>
              <CellLink
                href={`/admin/tickets/${ticket.id}`}
                sub={
                  <span className="flex items-center gap-2">
                    <TicketStatusBadge status={ticket.status} />#{ticket.id}
                    {ticket.department && ` · ${ticket.department}`}
                  </span>
                }
              >
                {ticket.subject}
              </CellLink>
              <Cell>
                {ticket.user ? (
                  <Link
                    href={`/admin/users/${ticket.user.id}`}
                    className="hover:text-primary hover:underline"
                  >
                    {ticket.user.name}
                  </Link>
                ) : (
                  tCommon('none')
                )}
              </Cell>
              <Cell>
                <TicketPriorityLabel priority={ticket.priority} />
              </Cell>
              <Cell className="text-muted-foreground">
                {ticket.assigned_to?.name ?? t('nobody')}
              </Cell>
              <Cell className="whitespace-nowrap text-muted-foreground">
                {ticket.last_reply?.at && (
                  <>
                    {format.relativeTime(new Date(ticket.last_reply.at))}
                    <div className="text-xs">
                      {ticket.last_reply.staff
                        ? t('staffReplied')
                        : t('customerReplied')}
                    </div>
                  </>
                )}
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={tickets.meta}
        path="/admin/tickets"
        params={{
          search: query.search,
          status,
          assigned,
          user_id: query.user_id,
        }}
      />
    </>
  )
}
