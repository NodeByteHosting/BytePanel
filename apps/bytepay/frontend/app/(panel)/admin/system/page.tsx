import type { Metadata } from 'next'

import { getAdminSystem, requireAdmin } from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Info } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.system')
  return { title: t('title') }
}

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="min-w-0 truncate text-right font-mono text-xs">{value}</dd>
    </div>
  )
}

export default async function SystemPage() {
  await requireAdmin('admin.updates.update')
  const [system, t] = await Promise.all([
    getAdminSystem(),
    getTranslations('admin.system'),
  ])
  const env = system.environment

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
      />

      <div className="grid gap-6 lg:grid-cols-2">
        <SectionCard title={t('versions')}>
          <dl className="-m-6 divide-y divide-border/60">
            <Row label={t('running')} value={system.version} />
            <Row
              label={t('latest')}
              value={
                system.latest_version && system.latest_url ? (
                  <a
                    className="hover:underline"
                    href={system.latest_url}
                    rel="noreferrer"
                    target="_blank"
                  >
                    {system.latest_version}
                  </a>
                ) : (
                  '—'
                )
              }
            />
            <Row label={t('commit')} value={system.commit ?? '—'} />
          </dl>
        </SectionCard>
        <SectionCard title={t('environment')}>
          <dl className="-m-6 divide-y divide-border/60">
            {env.go && <Row label="Go" value={env.go} />}
            <Row label={t('database')} value={env.database} />
            <Row label={t('queue')} value={env.queue} />
            <Row label={t('cache')} value={env.cache} />
            <Row label={t('mail')} value={env.mail} />
            <Row label={t('timezone')} value={env.timezone} />
            <Row label={t('mode')} value={env.environment} />
          </dl>
        </SectionCard>
      </div>

      {system.upstream_ahead && system.latest_version && (
        <p className="flex items-start gap-2 rounded-xl border border-border bg-muted/40 px-4 py-3 text-sm">
          <Info className="mt-0.5 size-4 shrink-0" />
          {t('updateAvailable', { version: system.latest_version })}
        </p>
      )}
      {env.debug && (
        <p className="flex items-start gap-2 rounded-xl border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm">
          <Info className="mt-0.5 size-4 shrink-0 text-destructive" />
          {t('debugOn')}
        </p>
      )}
    </>
  )
}
