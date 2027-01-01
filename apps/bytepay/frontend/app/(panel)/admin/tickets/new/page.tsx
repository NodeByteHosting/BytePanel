import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminInvoiceOptions,
  getAdminTicketOptions,
  getAdminUser,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getTranslations } from 'next-intl/server'

import { NewTicketForm } from './new-ticket-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.manage')
  return { title: t('newTicket') }
}

type Props = { searchParams: Promise<{ user_id?: string }> }

export default async function NewTicketPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.tickets.create')
  const userId = parseId((await searchParams).user_id)
  const [options, user, services, t, tTickets] = await Promise.all([
    getAdminTicketOptions(),
    userId && can(admin, 'admin.users.viewAny') ? getAdminUser(userId) : null,
    userId && can(admin, 'admin.invoices.viewAny')
      ? getAdminInvoiceOptions(userId).then((data) => data.services)
      : [],
    getTranslations('admin.manage'),
    getTranslations('admin.tickets'),
  ])

  return (
    <>
      <PageHeader
        back={
          user
            ? { href: `/admin/users/${user.id}`, label: user.name }
            : { href: '/admin/tickets', label: tTickets('title') }
        }
        title={t('newTicket')}
        description={t('newTicketHint')}
      />
      <SectionCard title={t('ticketDetails')}>
        <NewTicketForm
          options={options}
          customer={
            user ? { id: user.id, name: user.name, email: user.email } : null
          }
          services={services}
        />
      </SectionCard>
    </>
  )
}
