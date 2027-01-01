import type { Metadata } from 'next'

import {
  getPaymentMethods,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { CreditCard } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { AddMethodDialog } from './add-method-dialog'
import { RemoveMethodButton } from './remove-method-button'
import { SetupReturn } from './setup-return'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('account.paymentMethods')
  return { title: t('title') }
}

interface Props {
  searchParams: Promise<{
    setup?: string
    gateway?: string
    setup_intent?: string
    redirect_status?: string
    approval_token_id?: string
  }>
}

export default async function PaymentMethodsPage({ searchParams }: Props) {
  const [data, query, t, format] = await Promise.all([
    getPaymentMethods(),
    searchParams,
    getTranslations('account.paymentMethods'),
    getFormatter(),
  ])

  const returningGateway =
    query.setup === 'return' ? parseId(query.gateway) : null

  return (
    <div className="space-y-6">
      {returningGateway && (
        <SetupReturn
          gatewayId={returningGateway}
          reference={query.setup_intent ?? query.approval_token_id ?? null}
          failed={query.redirect_status === 'failed'}
        />
      )}

      <SectionCard
        title={t('title')}
        description={t('description')}
        action={<AddMethodDialog gateways={data.gateways} />}
      >
        {data.gateways.length === 0 && (
          <p className="mb-4 text-sm text-muted-foreground">
            {t('unavailable')}
          </p>
        )}
        {data.methods.length === 0 ? (
          <EmptyState icon={CreditCard} title={t('empty')} />
        ) : (
          <ul className="divide-y divide-border/60">
            {data.methods.map((method) => (
              <li
                key={method.id}
                className="flex flex-wrap items-center gap-4 py-3 first:pt-0 last:pb-0"
              >
                <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted/60 text-muted-foreground">
                  <CreditCard className="size-5" />
                </span>
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{method.name}</p>
                  <p className="text-sm text-muted-foreground">
                    {[
                      method.gateway,
                      method.expiry &&
                        t('expires', {
                          date: format.dateTime(new Date(method.expiry), {
                            month: '2-digit',
                            year: 'numeric',
                          }),
                        }),
                      t('usedBy', { count: method.services_count }),
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                </div>
                <RemoveMethodButton id={method.id} name={method.name} />
              </li>
            ))}
          </ul>
        )}
      </SectionCard>
    </div>
  )
}
