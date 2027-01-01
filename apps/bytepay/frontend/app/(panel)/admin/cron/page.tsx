import type { Metadata } from 'next'

import {
  getAdminCronStats,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { StatCard } from '@/packages/ui/components/admin/stat-card'
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { CalendarClock, Clock, Timer } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { CronChart } from './cron-chart'
import { CRON_KEYS } from './keys'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.cron')
  return { title: t('title') }
}

const RANGES = ['7', '30', '90'] as const

type Props = { searchParams: Promise<{ days?: string }> }

export default async function CronPage({ searchParams }: Props) {
  await requireAdmin('admin.cron_stats.view')
  const query = await searchParams
  const range = RANGES.find((entry) => entry === query.days)
  const [stats, t, tCommon, format] = await Promise.all([
    getAdminCronStats(Number(range ?? 30)),
    getTranslations('admin.cron'),
    getTranslations('admin.common'),
    getFormatter(),
  ])
  const ago = (value: string | null) =>
    value ? format.relativeTime(new Date(value)) : t('never')

  return (
    <>
      <PageHeader title={t('title')} description={t('subtitle')} />
      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard
          icon={Timer}
          tone={stats.scheduler_healthy ? 'success' : 'danger'}
          label={t('scheduler')}
          value={ago(stats.last_scheduler_run)}
          hint={stats.scheduler_healthy ? t('schedulerOk') : t('schedulerDown')}
        />
        <StatCard
          icon={Clock}
          tone={stats.cron_healthy ? 'success' : 'warning'}
          label={t('lastRun')}
          value={ago(stats.last_cron_run)}
          hint={stats.cron_healthy ? t('cronOk') : t('cronLate')}
        />
        <StatCard
          icon={CalendarClock}
          label={t('nextRun')}
          value={format.relativeTime(new Date(stats.next_cron_run))}
          hint={format.dateTime(new Date(stats.next_cron_run), {
            dateStyle: 'medium',
            timeStyle: 'short',
          })}
        />
      </div>

      <FilterTabs
        path="/admin/cron"
        param="days"
        current={range === '30' ? undefined : range}
        options={[
          { value: '7', label: t('range', { days: 7 }) },
          { value: undefined, label: t('range', { days: 30 }) },
          { value: '90', label: t('range', { days: 90 }) },
        ]}
      />

      <div className="grid gap-3 sm:grid-cols-3 lg:grid-cols-5">
        {CRON_KEYS.map((key) => (
          <div
            key={key}
            className="rounded-xl border border-border/60 bg-card/60 px-4 py-3"
          >
            <p className="text-xs text-muted-foreground">{t(`keys.${key}`)}</p>
            <p className="text-2xl font-semibold tabular-nums">
              {format.number(stats.totals[key] ?? 0)}
            </p>
          </div>
        ))}
      </div>

      <SectionCard title={t('chartTitle', { days: stats.days })}>
        {stats.series.some((day) => CRON_KEYS.some((key) => day[key] > 0)) ? (
          <CronChart series={stats.series} />
        ) : (
          <p className="py-10 text-center text-sm text-muted-foreground">
            {tCommon('noResults')}
          </p>
        )}
      </SectionCard>
    </>
  )
}
