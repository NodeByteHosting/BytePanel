import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminProduct,
  getAdminProductOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { ExternalLink } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { deleteProductAction } from '../../config-actions'
import { DuplicateProductButton } from '../_editor/duplicate-button'
import { ProductEditor } from '../_editor/product-editor'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminProduct(id)).name } : {}
}

export default async function AdminProductPage({ params }: Props) {
  const admin = await requireAdmin('admin.products.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [product, options, t, tProducts] = await Promise.all([
    getAdminProduct(id),
    getAdminProductOptions(),
    getTranslations('admin.productEditor'),
    getTranslations('admin.products'),
  ])
  const category = options.categories.find(
    (entry) => entry.id === product.category_id
  )

  return (
    <>
      <PageHeader
        back={{ href: '/admin/products', label: tProducts('title') }}
        title={product.name}
        badge={
          product.hidden && (
            <span className="rounded-full bg-muted px-2.5 py-0.5 text-xs font-medium text-muted-foreground">
              {t('hidden')}
            </span>
          )
        }
        description={[
          `#${product.id}`,
          category?.name,
          t('servicesCount', { count: product.services_count }),
        ]
          .filter(Boolean)
          .join(' · ')}
        actions={
          <>
            {!product.hidden && category && (
              <Button asChild variant="ghost" className="rounded-full">
                <Link
                  href={`/store/${category.slug}/${product.slug}`}
                  target="_blank"
                >
                  <ExternalLink className="size-4" />
                  {t('viewInStore')}
                </Link>
              </Button>
            )}
            {can(admin, 'admin.products.create') && (
              <DuplicateProductButton id={product.id} />
            )}
            {can(admin, 'admin.products.delete') &&
              product.services_count === 0 && (
                <DeleteButton
                  action={deleteProductAction.bind(null, product.id)}
                  title={t('deleteTitle', { name: product.name })}
                  description={t('deleteConfirm')}
                  redirectTo="/admin/products"
                />
              )}
          </>
        }
      />
      <ProductEditor
        product={product}
        options={options}
        canSave={can(admin, 'admin.products.update')}
      />
    </>
  )
}
