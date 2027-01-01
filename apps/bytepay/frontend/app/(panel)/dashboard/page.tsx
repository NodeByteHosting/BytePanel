import type { Metadata } from 'next'
import Link from 'next/link'

import { getPanelConfig, requireUser } from '@/packages/core/lib/server/auth'
import {
  getDashboard,
  listAnnouncements,
} from '@/packages/core/lib/server/client-area'
import { availableTrials } from '@/packages/core/lib/server/free-trials'
import type { Money } from '@/packages/core/types/api'
import {
  BillingCycle,
  InvoiceTitle,
  ServicePrice,
} from '@/packages/ui/components/panel/billing'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import {
  InvoiceStatusBadge,
  ServiceStatusBadge,
} from '@/packages/ui/components/panel/status-badge'
import { TrialCard } from '@/packages/ui/components/store/trial-card'
import { Button } from '@/packages/ui/components/ui/button'
import {
  ArrowRight,
  CreditCard,
  LifeBuoy,
  type LucideIcon,
  MailWarning,
  Megaphone,
  Receipt,
  Server,
  Wallet,
} from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('nav')
  return { title: t('dashboard') }
}

const joinMoney = (amounts: Money[]) =>
  amounts.map((m) => m.formatted).join(' + ')

function StatCard({
  href,
  label,
  value,
  hint,
  icon: Icon,
}: {
  href: string
  label: string
  value: React.ReactNode
  hint: React.ReactNode
  icon: LucideIcon
}) {
  return (
    <Link
      href={href}
      className="group rounded-xl border border-border/60 bg-card/60 p-5 transition-colors hover:border-primary/40 hover:bg-card"
    >
      <div className="flex items-center justify-between">
        <p className="text-sm font-medium text-muted-foreground">{label}</p>
        <span className="flex size-9 items-center justify-center rounded-lg bg-primary/10 text-primary transition-colors group-hover:bg-primary/15">
          <Icon className="size-4" />
        </span>
      </div>
      <p className="mt-3 text-2xl font-bold tabular-nums">{value}</p>
      <p className="mt-1 truncate text-xs text-muted-foreground">{hint}</p>
    </Link>
  )
}

function Section({
  title,
  href,
  linkLabel,
  children,
}: {
  title: string
  href: string
  linkLabel: string
  children: React.ReactNode
}) {
  return (
    <section className="space-y-3">
      <div className="flex items-center justify-between">
        <h2 className="text-lg font-semibold">{title}</h2>
        <Link
          href={href}
          className="inline-flex items-center gap-1 text-sm text-primary hover:underline"
        >
          {linkLabel}
          <ArrowRight className="size-3.5" />
        </Link>
      </div>
      {children}
    </section>
  )
}

const NEWS_MAX_AGE_MS = 30 * 24 * 60 * 60 * 1000

async function latestNews() {
  try {
    if (!(await getPanelConfig()).features?.announcements) return null
    const latest = (await listAnnouncements(1, 1)).data[0]
    return latest &&
      Date.now() - new Date(latest.published_at).getTime() < NEWS_MAX_AGE_MS
      ? latest
      : null
  } catch {
    return null
  }
}

export default async function DashboardPage() {
  const [user, dashboard, news, trials, t, format] = await Promise.all([
    requireUser(),
    getDashboard(),
    latestNews(),
    availableTrials().then((list) =>
      list.filter((trial) => trial.eligibility === null && trial.in_stock)
    ),
    getTranslations(),
    getFormatter(),
  ])

  return (
    <div className="mx-auto max-w-6xl space-y-8">
      <div className="space-y-1">
        <h1 className="text-3xl font-bold tracking-tight">
          {t('dashboard.greeting', { name: user.first_name || user.name })}
        </h1>
        <p className="text-muted-foreground">{t('dashboard.subtitle')}</p>
      </div>

      {!user.email_verified && (
        <div className="flex flex-col gap-3 rounded-xl border border-primary/30 bg-primary/5 p-4 sm:flex-row sm:items-center">
          <MailWarning className="size-5 shrink-0 text-primary" />
          <p className="flex-1 text-sm">{t('dashboard.verifyBanner')}</p>
          <Button asChild size="sm" className="rounded-full">
            <Link href="/verify-email">{t('dashboard.verifyAction')}</Link>
          </Button>
        </div>
      )}

      {news && (
        <Link
          href={`/announcements/${news.slug}`}
          className="group flex items-center gap-4 rounded-xl border border-border/60 bg-card/60 p-4 transition-colors hover:border-primary/50"
        >
          <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <Megaphone className="size-5" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-xs font-medium text-muted-foreground">
              {t('dashboard.news')} ·{' '}
              {format.dateTime(new Date(news.published_at), {
                dateStyle: 'medium',
              })}
            </p>
            <p className="truncate font-medium group-hover:text-primary">
              {news.title}
            </p>
          </div>
          <ArrowRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
        </Link>
      )}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          href="/services?status=active"
          label={t('dashboard.cards.services')}
          value={dashboard.counts.active_services}
          hint={t('dashboard.cards.servicesHint')}
          icon={Server}
        />
        <StatCard
          href="/invoices?status=pending"
          label={t('dashboard.cards.invoices')}
          value={dashboard.counts.unpaid_invoices}
          hint={
            dashboard.outstanding.length
              ? t('dashboard.cards.outstanding', {
                  amount: joinMoney(dashboard.outstanding),
                })
              : t('dashboard.cards.allPaid')
          }
          icon={CreditCard}
        />
        <StatCard
          href="/tickets"
          label={t('dashboard.cards.tickets')}
          value={dashboard.counts.open_tickets}
          hint={t('dashboard.cards.ticketsHint')}
          icon={LifeBuoy}
        />
        <StatCard
          href="/account/credits"
          label={t('dashboard.cards.credit')}
          value={dashboard.credits.length ? joinMoney(dashboard.credits) : '—'}
          hint={
            dashboard.credits.length
              ? t('account.credits.description')
              : t('dashboard.cards.noCredit')
          }
          icon={Wallet}
        />
      </div>

      <div className="grid gap-8 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
        <Section
          title={t('dashboard.yourServices')}
          href="/services"
          linkLabel={t('common.viewAll')}
        >
          {dashboard.services.length === 0 ? (
            <EmptyState
              icon={Server}
              title={t('dashboard.noServices')}
              action={
                <Button asChild className="rounded-full">
                  <Link href="/store">{t('dashboard.browseStore')}</Link>
                </Button>
              }
            />
          ) : (
            <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
              {dashboard.services.map((service) => (
                <li key={service.id}>
                  <Link
                    href={`/services/${service.id}`}
                    className="flex items-center gap-4 px-4 py-3.5 transition-colors hover:bg-muted/40"
                  >
                    <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                      <Server className="size-4" />
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-medium">{service.label}</p>
                      <p className="truncate text-sm text-muted-foreground">
                        {service.product.category?.name ?? service.product.name}{' '}
                        · <BillingCycle plan={service.plan} />
                      </p>
                    </div>
                    <div className="hidden text-right text-sm sm:block">
                      <ServicePrice service={service} />
                      {service.expires_at && (
                        <p className="text-xs text-muted-foreground">
                          {t('services.renewsOn', {
                            date: format.dateTime(
                              new Date(service.expires_at),
                              { dateStyle: 'medium' }
                            ),
                          })}
                        </p>
                      )}
                    </div>
                    <ServiceStatusBadge service={service} />
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Section>

        <Section
          title={t('dashboard.unpaidInvoices')}
          href="/invoices?status=pending"
          linkLabel={t('common.viewAll')}
        >
          {dashboard.unpaid_invoices.length === 0 ? (
            <EmptyState icon={Receipt} title={t('dashboard.noUnpaid')} />
          ) : (
            <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
              {dashboard.unpaid_invoices.map((invoice) => (
                <li key={invoice.id}>
                  <Link
                    href={`/invoices/${invoice.id}`}
                    className="flex items-center gap-3 px-4 py-3.5 transition-colors hover:bg-muted/40"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-medium">
                        <InvoiceTitle invoice={invoice} />
                      </p>
                      {invoice.due_at && (
                        <p className="text-xs text-muted-foreground">
                          {t('invoices.detail.due')}{' '}
                          {format.dateTime(new Date(invoice.due_at), {
                            dateStyle: 'medium',
                          })}
                        </p>
                      )}
                    </div>
                    <span className="font-semibold tabular-nums">
                      {invoice.remaining.formatted}
                    </span>
                    <InvoiceStatusBadge invoice={invoice} />
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Section>
      </div>
      {trials.length > 0 && (
        <section className="space-y-3">
          <h2 className="font-semibold">{t('dashboard.trials')}</h2>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {trials.map((trial) => (
              <TrialCard key={trial.slug} trial={trial} />
            ))}
          </div>
        </section>
      )}
    </div>
  )
}
