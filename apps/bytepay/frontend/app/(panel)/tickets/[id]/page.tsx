import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import {
  getTicket,
  getTicketOptions,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { TicketStatusBadge } from '@/packages/ui/components/panel/status-ticket'
import { TicketThread } from '@/packages/ui/components/tickets/ticket-thread'
import { getTranslations } from 'next-intl/server'

import { CloseTicketButton } from './close-button'
import { ReplyForm } from './reply-form'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  if (!id) return {}
  const ticket = await getTicket(id)
  return { title: ticket.subject }
}

export default async function TicketPage({ params }: Props) {
  const id = parseId((await params).id)
  if (!id) notFound()

  const [ticket, options, t] = await Promise.all([
    getTicket(id),
    getTicketOptions(),
    getTranslations('tickets'),
  ])

  return (
    <div className="mx-auto max-w-4xl space-y-6">
      <PageHeader
        back={{ href: '/tickets', label: t('title') }}
        title={ticket.subject}
        badge={<TicketStatusBadge status={ticket.status} />}
        description={[
          `#${ticket.id}`,
          ticket.department,
          ticket.service?.label,
          t(`priority.${ticket.priority}`),
        ]
          .filter(Boolean)
          .join(' · ')}
        actions={
          ticket.status !== 'closed' &&
          ticket.client_closing_enabled && (
            <CloseTicketButton ticketId={ticket.id} />
          )
        }
      />

      <TicketThread
        messages={ticket.messages}
        viewer="customer"
        attachmentBase={`/tickets/${ticket.id}/attachments`}
      />

      <ReplyForm
        ticketId={ticket.id}
        closed={ticket.status === 'closed'}
        maxAttachments={options.max_attachments}
        maxKb={options.max_attachment_kb}
      />
    </div>
  )
}
