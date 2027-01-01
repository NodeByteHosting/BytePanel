import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminCoupon,
  getAdminCouponOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getTranslations } from 'next-intl/server'

import { deleteCouponAction } from '../../config-actions'
import { CouponForm } from '../coupon-form'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminCoupon(id)).code } : {}
}

export default async function AdminCouponPage({ params }: Props) {
  const admin = await requireAdmin('admin.coupons.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [coupon, options, t] = await Promise.all([
    getAdminCoupon(id),
    getAdminCouponOptions(),
    getTranslations('admin.coupons'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/coupons', label: t('title') }}
        title={coupon.code}
        description={t('usedTimes', { count: coupon.uses })}
        actions={
          can(admin, 'admin.coupons.delete') && (
            <DeleteButton
              action={deleteCouponAction.bind(null, coupon.id)}
              title={t('deleteTitle', { code: coupon.code })}
              description={t('deleteConfirm')}
              redirectTo="/admin/coupons"
            />
          )
        }
      />
      <SectionCard title={t('details')}>
        <CouponForm
          coupon={coupon}
          options={options}
          canSave={can(admin, 'admin.coupons.update')}
        />
      </SectionCard>
    </>
  )
}
