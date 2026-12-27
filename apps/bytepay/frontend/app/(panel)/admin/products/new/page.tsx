import type { Metadata } from 'next'

import {
  getAdminProductOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { ProductEditor } from '../_editor/product-editor'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.productEditor')
  return { title: t('new') }
}

export default async function NewProductPage() {
  await requireAdmin('admin.products.create')
  const [options, t, tProducts] = await Promise.all([
    getAdminProductOptions(),
    getTranslations('admin.productEditor'),
    getTranslations('admin.products'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/products', label: tProducts('title') }}
        title={t('new')}
        description={t('newHint')}
      />
      <ProductEditor product={null} options={options} canSave />
    </>
  )
}
