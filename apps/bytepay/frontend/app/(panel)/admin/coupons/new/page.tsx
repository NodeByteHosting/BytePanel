import type { Metadata } from 'next'

import {
  getAdminCouponOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getTranslations } from 'next-intl/server'

import { CouponForm } from '../coupon-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.coupons')
  return { title: t('new') }
}

export default async function NewCouponPage() {
  await requireAdmin('admin.coupons.create')
  const [options, t] = await Promise.all([
    getAdminCouponOptions(),
    getTranslations('admin.coupons'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/coupons', label: t('title') }}
        title={t('new')}
      />
      <SectionCard title={t('details')}>
        <CouponForm coupon={null} options={options} canSave />
      </SectionCard>
    </>
  )
}
