import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminAffiliate,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { StatCard } from '@/packages/ui/components/admin/stat-card'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Eye, ShoppingCart, UserPlus, Wallet } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { deleteAffiliateAction } from '../../content-actions'
import { AffiliateFields } from '../affiliate-form'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminAffiliate(id)).code } : {}
}

export default async function AffiliatePage({ params }: Props) {
  const admin = await requireAdmin('admin.affiliates.view')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [affiliate, t, tCommon, format] = await Promise.all([
    getAdminAffiliate(id),
    getTranslations('admin.affiliates'),
    getTranslations('admin.common'),
    getFormatter(),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/affiliates', label: t('title') }}
        title={<span className="font-mono">{affiliate.code}</span>}
        description={
          affiliate.user ? (
            <Link
              href={`/admin/users/${affiliate.user.id}`}
              className="hover:text-primary hover:underline"
            >
              {affiliate.user.name} · {affiliate.user.email}
            </Link>
          ) : undefined
        }
      />
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          icon={Eye}
          label={t('visitors')}
          value={format.number(affiliate.visitors)}
        />
        <StatCard
          icon={UserPlus}
          label={t('signups')}
          value={format.number(affiliate.signups)}
        />
        <StatCard
          icon={ShoppingCart}
          label={t('orders')}
          value={format.number(affiliate.orders)}
        />
        <StatCard
          icon={Wallet}
          tone="success"
          label={t('earnings', { percent: affiliate.effective_reward })}
          value={
            affiliate.earnings.length
              ? affiliate.earnings.map((money) => money.formatted).join(' · ')
              : tCommon('none')
          }
        />
      </div>

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <section className="grid content-start gap-3">
          <h2 className="font-semibold">{t('recentOrders')}</h2>
          {affiliate.recent_orders.length === 0 ? (
            <p className="rounded-xl border border-dashed border-border/80 px-4 py-8 text-center text-sm text-muted-foreground">
              {t('noOrders')}
            </p>
          ) : (
            <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
              {affiliate.recent_orders.map((order) => (
                <li key={order.id}>
                  <Link
                    href={`/admin/orders/${order.id}`}
                    className="flex items-center gap-3 px-4 py-3 text-sm hover:bg-muted/40"
                  >
                    <span className="font-medium">#{order.id}</span>
                    <span className="min-w-0 flex-1 truncate text-muted-foreground">
                      {order.user?.name ?? tCommon('none')}
                    </span>
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {format.dateTime(new Date(order.created_at), {
                        dateStyle: 'medium',
                      })}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
        <aside className="grid content-start gap-4">
          <div className="rounded-2xl border border-border/60 bg-card/60 p-5">
            <AffiliateFields
              affiliate={affiliate}
              defaultReward={affiliate.default_reward}
              canSave={can(admin, 'admin.affiliates.update')}
            />
          </div>
          {can(admin, 'admin.affiliates.delete') && (
            <DeleteButton
              action={deleteAffiliateAction.bind(null, affiliate.id)}
              title={t('deleteTitle', { code: affiliate.code })}
              description={t('deleteConfirm')}
              redirectTo="/admin/affiliates"
            />
          )}
        </aside>
      </div>
    </>
  )
}
