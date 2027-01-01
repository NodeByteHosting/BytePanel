import type { Metadata } from 'next'
import Link from 'next/link'

import { getAdminDashboard } from '@/packages/core/lib/server/admin'
import type { AdminDashboard } from '@/packages/core/types/admin'
import { StatCard } from '@/packages/ui/components/admin/stat-card'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { TicketPriorityLabel } from '@/packages/ui/components/panel/status-ticket'
import { LifeBuoy, Receipt, Server, TrendingUp, Users } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.dashboard')
  return { title: t('title') }
}

function Section({
  title,
  href,
  linkLabel,
  children,
}: {
  title: string
  href?: string
  linkLabel?: string
  children: React.ReactNode
}) {
  return (
    <section className="rounded-xl border border-border/60 bg-card/60">
      <div className="flex items-center justify-between border-b border-border/60 px-5 py-3">
        <h2 className="text-sm font-semibold">{title}</h2>
        {href && (
          <Link href={href} className="text-xs text-primary hover:underline">
            {linkLabel}
          </Link>
        )}
      </div>
      <div className="p-5">{children}</div>
    </section>
  )
}

function RevenueChart({
  revenue,
  label,
}: {
  revenue: NonNullable<AdminDashboard['revenue']>
  label: string
}) {
  const max = Math.max(...revenue.series.map((point) => point.amount), 1)

  return (
    <div>
      <p className="mb-3 text-xs text-muted-foreground">{label}</p>
      <div
        className="flex h-32 items-end gap-[3px]"
        role="img"
        aria-label={label}
      >
        {revenue.series.map((point) => (
          <div
            key={point.date}
            title={`${point.date}: ${point.amount.toFixed(2)} ${revenue.currency}`}
            className="flex-1 rounded-t-sm bg-primary/70 transition-colors hover:bg-primary"
            style={{
              height: `${Math.max((point.amount / max) * 100, point.amount > 0 ? 4 : 1)}%`,
            }}
          />
        ))}
      </div>
    </div>
  )
}

export default async function AdminDashboardPage() {
  const [data, t, tCommon, format] = await Promise.all([
    getAdminDashboard(),
    getTranslations('admin.dashboard'),
    getTranslations('admin.common'),
    getFormatter(),
  ])
  const primary = data.revenue?.totals[0]

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle', { days: data.revenue?.days ?? 30 })}
      />

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {data.revenue && (
          <StatCard
            label={t('revenue')}
            icon={TrendingUp}
            tone="success"
            value={primary?.total.formatted ?? '0'}
            hint={
              primary
                ? `${t('net', { amount: primary.net.formatted })} · ${t('vsPrevious', { amount: primary.previous.formatted })}`
                : null
            }
          />
        )}
        {data.unpaid_invoices && (
          <StatCard
            label={t('unpaid')}
            icon={Receipt}
            tone={data.unpaid_invoices.overdue > 0 ? 'warning' : 'primary'}
            href="/admin/invoices?status=pending"
            value={data.unpaid_invoices.count}
            hint={[
              data.unpaid_invoices.totals
                .map((money) => money.formatted)
                .join(' + '),
              t('overdue', { count: data.unpaid_invoices.overdue }),
            ]
              .filter(Boolean)
              .join(' · ')}
          />
        )}
        {data.services && (
          <StatCard
            label={t('activeServices')}
            icon={Server}
            href="/admin/services?status=active"
            value={data.services.active}
            hint={t('servicesBreakdown', {
              pending: data.services.pending,
              suspended: data.services.suspended,
            })}
          />
        )}
        {data.tickets && (
          <StatCard
            label={t('openTickets')}
            icon={LifeBuoy}
            tone={data.tickets.open > 0 ? 'warning' : 'primary'}
            href="/admin/tickets?status=open"
            value={data.tickets.open}
            hint={t('awaitingCustomer', { count: data.tickets.replied })}
          />
        )}
        {data.users && !data.revenue && (
          <StatCard
            label={t('users')}
            icon={Users}
            href="/admin/users"
            value={data.users.total}
            hint={t('newUsers', { count: data.users.new })}
          />
        )}
      </div>

      {data.revenue && (
        <section className="rounded-xl border border-border/60 bg-card/60 p-5">
          <RevenueChart
            revenue={data.revenue}
            label={t('dailyRevenue', { currency: data.revenue.currency })}
          />
          {data.revenue.totals.length > 1 && (
            <p className="mt-3 text-xs text-muted-foreground">
              {data.revenue.totals
                .slice(1)
                .map((row) => `${row.currency}: ${row.total.formatted}`)
                .join(' · ')}
            </p>
          )}
        </section>
      )}

      <div className="grid gap-6 lg:grid-cols-2">
        {data.tickets && (
          <Section
            title={t('latestTickets')}
            href="/admin/tickets?status=open"
            linkLabel={tCommon('viewAll')}
          >
            {data.tickets.latest_open.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                {t('noOpenTickets')}
              </p>
            ) : (
              <ul className="divide-y divide-border/40">
                {data.tickets.latest_open.map((ticket) => (
                  <li
                    key={ticket.id}
                    className="flex items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
                  >
                    <div className="min-w-0">
                      <Link
                        href={`/admin/tickets/${ticket.id}`}
                        className="block truncate text-sm font-medium hover:text-primary"
                      >
                        {ticket.subject}
                      </Link>
                      <p className="truncate text-xs text-muted-foreground">
                        {[
                          ticket.user?.name,
                          ticket.department,
                          ticket.updated_at &&
                            format.relativeTime(new Date(ticket.updated_at)),
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </p>
                    </div>
                    <TicketPriorityLabel priority={ticket.priority} />
                  </li>
                ))}
              </ul>
            )}
          </Section>
        )}

        {data.orders && (
          <Section
            title={t('latestOrders')}
            href="/admin/orders"
            linkLabel={tCommon('viewAll')}
          >
            {data.orders.latest.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('noOrders')}</p>
            ) : (
              <ul className="divide-y divide-border/40">
                {data.orders.latest.map((order) => (
                  <li
                    key={order.id}
                    className="flex items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
                  >
                    <div className="min-w-0">
                      <Link
                        href={`/admin/orders/${order.id}`}
                        className="block truncate text-sm font-medium hover:text-primary"
                      >
                        #{order.id} · {order.products.join(', ') || '—'}
                      </Link>
                      <p className="truncate text-xs text-muted-foreground">
                        {[
                          order.user?.name,
                          order.created_at &&
                            format.relativeTime(new Date(order.created_at)),
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </p>
                    </div>
                    <span className="shrink-0 text-sm font-semibold tabular-nums">
                      {order.total.formatted}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Section>
        )}
      </div>
    </>
  )
}
