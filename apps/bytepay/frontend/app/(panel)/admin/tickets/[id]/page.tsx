import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import {
  getAdminTicket,
  getAdminTicketOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { TicketStatusBadge } from '@/packages/ui/components/panel/status-ticket'
import { TicketThread } from '@/packages/ui/components/tickets/ticket-thread'
import { getTranslations } from 'next-intl/server'

import { deleteTicketAction } from '../../manage-actions'

import { StaffReply } from './staff-reply'
import { TicketControls } from './ticket-controls'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminTicket(id)).subject } : {}
}

export default async function AdminTicketPage({ params }: Props) {
  await requireAdmin('admin.tickets.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [ticket, options, t, tCommon, tManage] = await Promise.all([
    getAdminTicket(id),
    getAdminTicketOptions(),
    getTranslations('admin.tickets'),
    getTranslations('admin.common'),
    getTranslations('admin.manage'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/tickets', label: t('title') }}
        title={ticket.subject}
        badge={<TicketStatusBadge status={ticket.status} />}
        description={[
          `#${ticket.id}`,
          t('messages', { count: ticket.message_count }),
        ].join(' · ')}
        actions={
          ticket.can_delete && (
            <DeleteButton
              action={deleteTicketAction.bind(null, ticket.id)}
              title={tManage('deleteTicketTitle')}
              description={tManage('deleteTicketConfirm')}
              redirectTo="/admin/tickets"
            />
          )
        }
      />

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
        <div className="min-w-0 space-y-4">
          <TicketThread
            messages={ticket.messages}
            viewer="staff"
            attachmentBase={`/admin/tickets/${ticket.id}/attachments`}
          />
          {ticket.can_update && <StaffReply ticketId={ticket.id} />}
        </div>

        <div className="space-y-6 lg:sticky lg:top-20 lg:self-start">
          <SectionCard title={t('details')}>
            <div className="grid gap-4">
              <div className="grid gap-0.5 text-sm">
                <span className="text-xs uppercase tracking-wide text-muted-foreground">
                  {tCommon('customer')}
                </span>
                {ticket.user ? (
                  <Link
                    href={`/admin/users/${ticket.user.id}`}
                    className="font-medium hover:text-primary hover:underline"
                  >
                    {ticket.user.name}
                    <span className="block text-xs font-normal text-muted-foreground">
                      {ticket.user.email}
                    </span>
                  </Link>
                ) : (
                  tCommon('none')
                )}
              </div>
              {ticket.service && (
                <div className="grid gap-0.5 text-sm">
                  <span className="text-xs uppercase tracking-wide text-muted-foreground">
                    {t('service')}
                  </span>
                  <Link
                    href={`/admin/services/${ticket.service.id}`}
                    className="font-medium hover:text-primary hover:underline"
                  >
                    {ticket.service.label}
                  </Link>
                </div>
              )}
              <TicketControls ticket={ticket} options={options} />
            </div>
          </SectionCard>
        </div>
      </div>
    </>
  )
}
