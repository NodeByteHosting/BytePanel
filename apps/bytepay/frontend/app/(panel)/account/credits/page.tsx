import type { Metadata } from 'next'
import Link from 'next/link'

import { getPanelConfig } from '@/packages/core/lib/server/auth'
import { getCredits } from '@/packages/core/lib/server/client-area'
import { FraudDeviceScript } from '@/packages/ui/components/fraud-device-script'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Button } from '@/packages/ui/components/ui/button'
import { Clock, Wallet } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { TopUpForm } from './top-up-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('account.credits')
  return { title: t('title') }
}

export default async function CreditsPage() {
  const [credits, t, config] = await Promise.all([
    getCredits(),
    getTranslations('account.credits'),
    getPanelConfig().catch(() => null),
  ])

  return (
    <div className="space-y-6">
      <SectionCard title={t('title')} description={t('description')}>
        {credits.balances.length === 0 ? (
          <EmptyState icon={Wallet} title={t('empty')} />
        ) : (
          <div className="grid gap-4 sm:grid-cols-2">
            {credits.balances.map((credit) => (
              <div
                key={credit.currency}
                className="rounded-xl border border-border/60 bg-background/40 p-5"
              >
                <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                  {credit.currency}
                </p>
                <p className="mt-1 text-3xl font-bold tabular-nums">
                  {credit.formatted}
                </p>
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <SectionCard title={t('topUp')} description={t('topUpDescription')}>
        {!credits.enabled ? (
          <p className="text-sm text-muted-foreground">{t('disabled')}</p>
        ) : credits.pending_invoice_id ? (
          <div className="flex flex-col gap-4 rounded-xl border border-amber-500/30 bg-amber-500/5 p-4 sm:flex-row sm:items-center sm:justify-between">
            <p className="flex items-center gap-3 text-sm">
              <Clock className="size-5 shrink-0 text-amber-500" />
              {t('pending')}
            </p>
            <Button asChild className="rounded-full">
              <Link href={`/invoices/${credits.pending_invoice_id}?pay=1`}>
                {t('payPending')}
              </Link>
            </Button>
          </div>
        ) : (
          <>
            <TopUpForm overview={credits} />
            <FraudDeviceScript enabled={config?.features?.fraud_device_check} />
          </>
        )}
      </SectionCard>
    </div>
  )
}
