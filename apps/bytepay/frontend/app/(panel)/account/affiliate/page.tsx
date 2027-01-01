import type { Metadata } from 'next'

import { getAffiliate } from '@/packages/core/lib/server/client-area'
import { getRequestContext } from '@/packages/core/lib/server/request-context'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { MousePointerClick, ShoppingBag, UserPlus, Wallet } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { JoinAffiliateForm } from './join-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('account.affiliate')
  return { title: t('title') }
}

export default async function AffiliatePage() {
  const [status, { origin }, t, format] = await Promise.all([
    getAffiliate(),
    getRequestContext(),
    getTranslations('account.affiliate'),
    getFormatter(),
  ])
  const affiliate = status.affiliate

  if (!affiliate) {
    return (
      <SectionCard title={t('title')} description={t('description')}>
        <div className="space-y-5">
          <ul className="grid gap-3 sm:grid-cols-3">
            {(['step1', 'step2', 'step3'] as const).map((step, index) => (
              <li
                key={step}
                className="rounded-xl border border-border/60 bg-card/60 p-4 text-sm"
              >
                <span className="mb-2 flex size-7 items-center justify-center rounded-full bg-primary/10 text-xs font-bold text-primary">
                  {index + 1}
                </span>
                {t(step, {
                  percent: status.reward_percent,
                  days: status.cookie_days,
                })}
              </li>
            ))}
          </ul>
          <JoinAffiliateForm custom={status.code_type === 'custom'} />
        </div>
      </SectionCard>
    )
  }

  const link = `${origin ?? ''}/?ref=${affiliate.code}`
  const stats = [
    {
      icon: MousePointerClick,
      label: t('visitors'),
      value: affiliate.visitors,
    },
    { icon: UserPlus, label: t('signups'), value: affiliate.signups },
    { icon: ShoppingBag, label: t('orders'), value: affiliate.orders },
  ]

  return (
    <div className="space-y-6">
      <SectionCard
        title={t('yourLink')}
        description={t('linkHint', { percent: status.reward_percent })}
      >
        <div className="flex items-center gap-2">
          <code className="min-w-0 flex-1 truncate rounded-lg bg-muted/60 px-3 py-2.5 font-mono text-sm">
            {link}
          </code>
          <CopyButton value={link} />
        </div>
        <p className="mt-3 text-xs text-muted-foreground">
          {t('anyPage', { code: affiliate.code })}
        </p>
      </SectionCard>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {stats.map((stat) => (
          <div
            key={stat.label}
            className="rounded-xl border border-border/60 bg-card/60 p-4"
          >
            <p className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
              <stat.icon className="size-3.5" />
              {stat.label}
            </p>
            <p className="mt-2 text-2xl font-bold tabular-nums">
              {format.number(stat.value)}
            </p>
          </div>
        ))}
        <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-4">
          <p className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
            <Wallet className="size-3.5" />
            {t('earned')}
          </p>
          <div className="mt-2 space-y-0.5">
            {affiliate.earnings.length === 0 ? (
              <p className="text-2xl font-bold tabular-nums">0</p>
            ) : (
              affiliate.earnings.map((money, index) => (
                <p
                  key={money.currency ?? index}
                  className="text-2xl font-bold tabular-nums"
                >
                  {money.formatted}
                </p>
              ))
            )}
          </div>
          <p className="mt-1 text-xs text-muted-foreground">
            {t('paidAsCredit')}
          </p>
        </div>
      </div>

      <SectionCard title={t('recent')}>
        {affiliate.recent.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('noReferrals')}</p>
        ) : (
          <ul className="divide-y divide-border/60">
            {affiliate.recent.map((row) => (
              <li
                key={row.order_id}
                className="flex items-center justify-between gap-3 py-2.5 text-sm"
              >
                <span>
                  {t('order', { id: row.order_id })}
                  <span className="ml-2 text-xs text-muted-foreground">
                    {format.dateTime(new Date(row.created_at), {
                      dateStyle: 'medium',
                    })}
                  </span>
                </span>
                <span
                  className={cn(
                    'rounded-full px-2.5 py-0.5 text-xs font-medium',
                    row.paid
                      ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                      : 'bg-muted text-muted-foreground'
                  )}
                >
                  {row.paid ? t('paid') : t('pending')}
                </span>
              </li>
            ))}
          </ul>
        )}
      </SectionCard>
    </div>
  )
}
