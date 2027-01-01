import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminCouponOptions,
  listAdminCoupons,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import type { AdminCoupon } from '@/packages/core/types/admin'
import {
  AdminRow,
  AdminTable,
  Cell,
  CellLink,
  EmptyRow,
} from '@/packages/ui/components/admin/admin-table'
import { SearchBar } from '@/packages/ui/components/admin/search-bar'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { Plus } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.coupons')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ search?: string; page?: string }> }

type CouponStatus = 'active' | 'scheduled' | 'expired' | 'usedUp'

function couponStatus(coupon: AdminCoupon, today: string): CouponStatus {
  if (coupon.starts_at && coupon.starts_at > today) return 'scheduled'
  if (coupon.expires_at && coupon.expires_at < today) return 'expired'
  if (coupon.max_uses && coupon.uses >= coupon.max_uses) return 'usedUp'
  return 'active'
}

const STATUS_STYLES: Record<CouponStatus, string> = {
  active: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  scheduled: 'bg-sky-500/10 text-sky-600 dark:text-sky-400',
  expired: 'bg-muted text-muted-foreground',
  usedUp: 'bg-amber-500/10 text-amber-600 dark:text-amber-400',
}

export default async function AdminCouponsPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.coupons.viewAny')
  const query = await searchParams

  const [coupons, options, t, tCommon, format] = await Promise.all([
    listAdminCoupons({ search: query.search, page: parseId(query.page) ?? 1 }),
    getAdminCouponOptions(),
    getTranslations('admin.coupons'),
    getTranslations('admin.common'),
    getFormatter(),
  ])

  const today = new Date().toISOString().slice(0, 10)
  const date = (value: string) =>
    format.dateTime(new Date(`${value}T00:00:00`), { dateStyle: 'medium' })

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.coupons.create') && (
            <Button asChild className="rounded-full">
              <Link href="/admin/coupons/new">
                <Plus className="size-4" />
                {t('new')}
              </Link>
            </Button>
          )
        }
      />
      <SearchBar
        path="/admin/coupons"
        value={query.search}
        placeholder={t('searchPlaceholder')}
      />

      <AdminTable
        head={[
          t('code'),
          t('discount'),
          t('usage'),
          t('validity'),
          t('status'),
        ]}
      >
        {coupons.data.length === 0 ? (
          <EmptyRow colSpan={5}>
            {query.search ? tCommon('noResults') : t('empty')}
          </EmptyRow>
        ) : (
          coupons.data.map((coupon) => {
            const status = couponStatus(coupon, today)
            return (
              <AdminRow key={coupon.id}>
                <CellLink
                  href={`/admin/coupons/${coupon.id}`}
                  sub={
                    coupon.products_count
                      ? t('productsCount', { count: coupon.products_count })
                      : t('allProducts')
                  }
                >
                  <span className="font-mono">{coupon.code}</span>
                </CellLink>
                <Cell>
                  <p className="font-medium tabular-nums">
                    {coupon.type === 'percentage'
                      ? `${Number(coupon.value)}%`
                      : `${Number(coupon.value).toFixed(2)} ${options.default_currency}`}
                  </p>
                  <p className="text-xs text-muted-foreground">
                    {t(`appliesToOptions.${coupon.applies_to}`)}
                    {' · '}
                    {coupon.recurring === 0
                      ? t('everyCycle')
                      : t('cycles', { count: coupon.recurring ?? 1 })}
                  </p>
                </Cell>
                <Cell className="tabular-nums">
                  {coupon.max_uses
                    ? `${coupon.uses} / ${coupon.max_uses}`
                    : coupon.uses}
                </Cell>
                <Cell className="text-xs text-muted-foreground">
                  {coupon.starts_at || coupon.expires_at
                    ? [
                        coupon.starts_at &&
                          t('from', { date: date(coupon.starts_at) }),
                        coupon.expires_at &&
                          t('until', { date: date(coupon.expires_at) }),
                      ]
                        .filter(Boolean)
                        .join(' · ')
                    : t('noExpiry')}
                </Cell>
                <Cell>
                  <span
                    className={cn(
                      'inline-flex rounded-full px-2.5 py-0.5 text-xs font-medium',
                      STATUS_STYLES[status]
                    )}
                  >
                    {t(`statuses.${status}`)}
                  </span>
                </Cell>
              </AdminRow>
            )
          })
        )}
      </AdminTable>
      <ListPagination
        meta={coupons.meta}
        path="/admin/coupons"
        params={{ search: query.search }}
      />
    </>
  )
}
