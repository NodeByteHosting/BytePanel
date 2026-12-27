import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  listAdminAudits,
  listAdminDebugLogs,
  listAdminEmailLogs,
  listAdminFailedJobs,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { SearchBar } from '@/packages/ui/components/admin/search-bar'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { ChevronRight } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { JobActions } from './job-actions'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.logs')
  return { title: t('title') }
}

const TABS = [
  { key: 'audit', permission: 'admin.audits.viewAny' },
  { key: 'emails', permission: 'admin.email_logs.viewAny' },
  { key: 'errors', permission: 'admin.debug_logs.view' },
  { key: 'http', permission: 'admin.debug_logs.view' },
  { key: 'jobs', permission: 'admin.failed_jobs.viewAny' },
] as const

type Tab = (typeof TABS)[number]['key']

type Props = {
  searchParams: Promise<{ tab?: string; search?: string; page?: string }>
}

function Empty({ children }: { children: React.ReactNode }) {
  return (
    <p className="rounded-xl border border-dashed border-border/80 px-6 py-10 text-center text-sm text-muted-foreground">
      {children}
    </p>
  )
}

const rowClass =
  'rounded-xl border border-border/60 bg-card/60 transition-colors'

function StatusPill({
  tone,
  children,
}: {
  tone: 'ok' | 'bad' | 'muted'
  children: React.ReactNode
}) {
  return (
    <span
      className={cn(
        'inline-flex shrink-0 rounded-full px-2 py-0.5 text-[11px] font-medium',
        tone === 'ok' &&
          'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
        tone === 'bad' && 'bg-destructive/10 text-destructive',
        tone === 'muted' && 'bg-muted text-muted-foreground'
      )}
    >
      {children}
    </span>
  )
}

export default async function AdminLogsPage({ searchParams }: Props) {
  const admin = await requireAdmin()
  const query = await searchParams
  const allowed = TABS.filter((tab) => can(admin, tab.permission))
  if (allowed.length === 0) notFound()

  const tab: Tab =
    allowed.find((entry) => entry.key === query.tab)?.key ?? allowed[0].key
  const page = parseId(query.page) ?? 1
  const listQuery = { search: query.search, page }

  const [t, format] = await Promise.all([
    getTranslations('admin.logs'),
    getFormatter(),
  ])
  const when = (value: string | null) =>
    value
      ? format.dateTime(new Date(value), {
          dateStyle: 'medium',
          timeStyle: 'short',
        })
      : '—'

  let body: React.ReactNode
  let meta = null

  if (tab === 'audit') {
    const audits = await listAdminAudits(listQuery)
    meta = audits.meta
    body =
      audits.data.length === 0 ? (
        <Empty>{t('empty')}</Empty>
      ) : (
        <ul className="grid gap-2">
          {audits.data.map((audit) => (
            <li key={audit.id}>
              <details className={cn(rowClass, 'group')}>
                <summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 text-sm [&::-webkit-details-marker]:hidden">
                  <ChevronRight className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-90" />
                  <StatusPill
                    tone={
                      audit.event === 'deleted'
                        ? 'bad'
                        : audit.event === 'created'
                          ? 'ok'
                          : 'muted'
                    }
                  >
                    {audit.event}
                  </StatusPill>
                  <span className="font-medium">
                    {audit.subject} #{audit.subject_id}
                  </span>
                  <span className="min-w-0 flex-1 truncate text-muted-foreground">
                    {audit.user
                      ? t('by', { name: audit.user.email })
                      : t('bySystem')}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {when(audit.created_at)}
                  </span>
                </summary>
                <div className="space-y-3 border-t border-border/60 px-4 py-3 text-sm">
                  {audit.changes.length === 0 ? (
                    <p className="text-muted-foreground">{t('noChanges')}</p>
                  ) : (
                    <div className="overflow-x-auto">
                      <table className="w-full min-w-[480px] text-xs">
                        <thead className="text-left text-muted-foreground">
                          <tr>
                            <th className="py-1 pr-3 font-medium">
                              {t('field')}
                            </th>
                            <th className="py-1 pr-3 font-medium">
                              {t('before')}
                            </th>
                            <th className="py-1 font-medium">{t('after')}</th>
                          </tr>
                        </thead>
                        <tbody className="font-mono">
                          {audit.changes.map((change) => (
                            <tr key={change.field} className="align-top">
                              <td className="py-1 pr-3 text-muted-foreground">
                                {change.field}
                              </td>
                              <td className="break-all py-1 pr-3 text-destructive/90">
                                {change.old ?? '—'}
                              </td>
                              <td className="break-all py-1 text-emerald-600 dark:text-emerald-400">
                                {change.new ?? '—'}
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                  <p className="text-xs text-muted-foreground">
                    {[audit.ip_address, audit.url].filter(Boolean).join(' · ')}
                  </p>
                </div>
              </details>
            </li>
          ))}
        </ul>
      )
  } else if (tab === 'emails') {
    const emails = await listAdminEmailLogs(listQuery)
    const canOpen = can(admin, 'admin.email_logs.view')
    meta = emails.meta
    body =
      emails.data.length === 0 ? (
        <Empty>{t('empty')}</Empty>
      ) : (
        <ul className="grid gap-2">
          {emails.data.map((email) => {
            const content = (
              <>
                <StatusPill
                  tone={
                    email.status === 'sent'
                      ? 'ok'
                      : email.status === 'failed'
                        ? 'bad'
                        : 'muted'
                  }
                >
                  {email.status}
                </StatusPill>
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{email.subject}</p>
                  <p className="truncate text-xs text-muted-foreground">
                    {email.error ?? email.to}
                  </p>
                </div>
                <span className="text-xs text-muted-foreground">
                  {when(email.sent_at ?? email.created_at)}
                </span>
              </>
            )
            return (
              <li key={email.id}>
                {canOpen ? (
                  <Link
                    href={`/admin/logs/emails/${email.id}`}
                    className={cn(
                      rowClass,
                      'flex items-center gap-3 px-4 py-3 text-sm hover:border-primary/50'
                    )}
                  >
                    {content}
                  </Link>
                ) : (
                  <div
                    className={cn(
                      rowClass,
                      'flex items-center gap-3 px-4 py-3 text-sm'
                    )}
                  >
                    {content}
                  </div>
                )}
              </li>
            )
          })}
        </ul>
      )
  } else if (tab === 'errors' || tab === 'http') {
    const logs = await listAdminDebugLogs({
      ...listQuery,
      type: tab === 'errors' ? 'exception' : 'http',
    })
    meta = logs.meta
    body =
      logs.data.length === 0 ? (
        <Empty>{t(tab === 'errors' ? 'noErrors' : 'noHttp')}</Empty>
      ) : (
        <ul className="grid gap-2">
          {logs.data.map((log) => (
            <li key={log.id}>
              <Link
                href={`/admin/logs/debug/${log.id}`}
                className={cn(
                  rowClass,
                  'flex items-center gap-3 px-4 py-3 text-sm hover:border-primary/50'
                )}
              >
                {log.status !== null && (
                  <StatusPill tone={Number(log.status) >= 400 ? 'bad' : 'ok'}>
                    {String(log.status)}
                  </StatusPill>
                )}
                <div className="min-w-0 flex-1">
                  <p className="truncate font-mono text-xs">{log.summary}</p>
                  {log.location && (
                    <p className="truncate text-xs text-muted-foreground">
                      {log.location}
                    </p>
                  )}
                </div>
                <span className="text-xs text-muted-foreground">
                  {when(log.created_at)}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )
  } else {
    const jobs = await listAdminFailedJobs({ page })
    meta = jobs.meta
    body =
      jobs.data.length === 0 ? (
        <Empty>{t('noJobs')}</Empty>
      ) : (
        <ul className="grid gap-2">
          {jobs.data.map((job) => (
            <li key={job.id}>
              <details className={cn(rowClass, 'group')}>
                <summary className="flex cursor-pointer list-none items-center gap-3 px-4 py-3 text-sm [&::-webkit-details-marker]:hidden">
                  <ChevronRight className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-90" />
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">{job.job}</p>
                    <p className="truncate text-xs text-destructive">
                      {job.error}
                    </p>
                  </div>
                  <span className="text-xs text-muted-foreground">
                    {when(job.failed_at)}
                  </span>
                </summary>
                <div className="space-y-3 border-t border-border/60 px-4 py-3">
                  <pre className="max-h-80 overflow-auto rounded-lg bg-muted/60 p-3 text-xs">
                    {job.exception}
                  </pre>
                  <JobActions id={job.id} />
                </div>
              </details>
            </li>
          ))}
        </ul>
      )
  }

  return (
    <>
      <PageHeader title={t('title')} description={t('subtitle')} />
      <nav
        aria-label={t('title')}
        className="-mx-4 flex gap-1 overflow-x-auto px-4 pb-1"
      >
        {allowed.map((entry) => (
          <Link
            key={entry.key}
            href={`/admin/logs?tab=${entry.key}`}
            aria-current={entry.key === tab ? 'page' : undefined}
            className={cn(
              'shrink-0 rounded-full px-3.5 py-1.5 text-sm font-medium transition-colors',
              entry.key === tab
                ? 'bg-primary/10 text-primary'
                : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
            )}
          >
            {t(`tabs.${entry.key}`)}
          </Link>
        ))}
      </nav>
      {tab !== 'jobs' && (
        <SearchBar
          path="/admin/logs"
          value={query.search}
          keep={{ tab }}
          placeholder={t(`search.${tab}`)}
        />
      )}
      {body}
      {meta && (
        <ListPagination
          meta={meta}
          path="/admin/logs"
          params={{ tab, search: query.search }}
        />
      )}
    </>
  )
}
