import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import {
  getAdminDebugLog,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getFormatter, getTranslations } from 'next-intl/server'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.logs')
  return { title: t('title') }
}

const pretty = (value: unknown) =>
  typeof value === 'string' ? value : JSON.stringify(value, null, 2)

export default async function DebugLogPage({ params }: Props) {
  await requireAdmin('admin.debug_logs.view')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [log, t, format] = await Promise.all([
    getAdminDebugLog(id),
    getTranslations('admin.logs'),
    getFormatter(),
  ])
  const context = log.context ?? {}
  const tab = log.type === 'http' ? 'http' : 'errors'

  return (
    <>
      <PageHeader
        back={{ href: `/admin/logs?tab=${tab}`, label: t(`tabs.${tab}`) }}
        title={
          <span className="break-all font-mono text-lg">{log.summary}</span>
        }
        description={[
          log.location,
          log.status !== null && t('status', { status: String(log.status) }),
          format.dateTime(new Date(log.created_at), {
            dateStyle: 'medium',
            timeStyle: 'medium',
          }),
        ]
          .filter(Boolean)
          .join(' · ')}
      />
      <div className="grid gap-4">
        {Object.entries(context)
          .filter(([key]) => !['message', 'method', 'url'].includes(key))
          .map(([key, value]) => (
            <SectionCard key={key} title={key.replace(/_/g, ' ')}>
              <pre className="max-h-[32rem] overflow-auto rounded-lg bg-muted/60 p-3 text-xs leading-relaxed">
                {pretty(value)}
              </pre>
            </SectionCard>
          ))}
      </div>
    </>
  )
}
