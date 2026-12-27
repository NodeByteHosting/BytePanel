import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminInvoiceOptions,
  getAdminUser,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getTranslations } from 'next-intl/server'

import { InvoiceEditor } from '../invoice-editor'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.manage')
  return { title: t('newInvoice') }
}

type Props = { searchParams: Promise<{ user_id?: string }> }

export default async function NewInvoicePage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.invoices.create')
  const userId = parseId((await searchParams).user_id)
  const [options, user, t, tInvoices] = await Promise.all([
    getAdminInvoiceOptions(userId ?? undefined),
    userId && can(admin, 'admin.users.viewAny') ? getAdminUser(userId) : null,
    getTranslations('admin.manage'),
    getTranslations('admin.invoices'),
  ])

  return (
    <>
      <PageHeader
        back={
          user
            ? { href: `/admin/users/${user.id}`, label: user.name }
            : { href: '/admin/invoices', label: tInvoices('title') }
        }
        title={t('newInvoice')}
        description={t('newInvoiceHint')}
      />
      <SectionCard title={t('invoiceDetails')}>
        <InvoiceEditor
          options={options}
          customer={
            user ? { id: user.id, name: user.name, email: user.email } : null
          }
        />
      </SectionCard>
    </>
  )
}
