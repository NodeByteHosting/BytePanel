import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import {
  getAdminEmailLog,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getFormatter, getTranslations } from 'next-intl/server'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.logs')
  return { title: t('tabs.emails') }
}

export default async function EmailLogPage({ params }: Props) {
  await requireAdmin('admin.email_logs.view')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [email, t, format] = await Promise.all([
    getAdminEmailLog(id),
    getTranslations('admin.logs'),
    getFormatter(),
  ])
  const sent = email.sent_at ?? email.created_at

  return (
    <>
      <PageHeader
        back={{ href: '/admin/logs?tab=emails', label: t('tabs.emails') }}
        title={email.subject}
        description={[
          t('to', { address: email.to }),
          email.status,
          sent &&
            format.dateTime(new Date(sent), {
              dateStyle: 'medium',
              timeStyle: 'short',
            }),
        ]
          .filter(Boolean)
          .join(' · ')}
      />
      {email.error && (
        <p className="rounded-xl border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm text-destructive">
          {email.error}
        </p>
      )}
      <SectionCard title={t('preview')}>
        <iframe
          title={email.subject}
          srcDoc={email.body}
          sandbox=""
          referrerPolicy="no-referrer"
          className="h-[70vh] w-full rounded-lg border border-border/60 bg-white"
        />
      </SectionCard>
    </>
  )
}
