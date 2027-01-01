import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminCategories,
  listAdminProducts,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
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
import { Plus, Server } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { CategoryFilter } from './category-filter'
import { ProductControls } from './product-controls'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.products')
  return { title: t('title') }
}

type Props = {
  searchParams: Promise<{
    search?: string
    category_id?: string
    page?: string
  }>
}

export default async function AdminProductsPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.products.viewAny')
  const query = await searchParams
  const categoryId = parseId(query.category_id) ?? undefined

  const [products, categories, t, tCommon, tBilling] = await Promise.all([
    listAdminProducts({
      search: query.search,
      category_id: categoryId,
      page: parseId(query.page) ?? 1,
    }),
    can(admin, 'admin.categories.viewAny')
      ? getAdminCategories()
      : Promise.resolve([]),
    getTranslations('admin.products'),
    getTranslations('admin.common'),
    getTranslations('billing'),
  ])
  const canUpdate = can(admin, 'admin.products.update')

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.products.create') && (
            <div className="flex flex-wrap gap-2">
              <Button asChild variant="outline" className="rounded-full">
                <Link href="/admin/products/import">
                  <Server className="size-4" />
                  {t('importDedicated')}
                </Link>
              </Button>
              <Button asChild className="rounded-full">
                <Link href="/admin/products/new">
                  <Plus className="size-4" />
                  {t('new')}
                </Link>
              </Button>
            </div>
          )
        }
      />
      <SearchBar
        path="/admin/products"
        value={query.search}
        keep={{ category_id: query.category_id }}
        placeholder={t('searchPlaceholder')}
      >
        {categories.length > 0 && (
          <CategoryFilter categories={categories} selected={categoryId} />
        )}
      </SearchBar>

      <AdminTable
        head={[
          t('title'),
          t('plans'),
          t('activeServices'),
          <span key="controls" className="block text-right">
            {t('stock')}
          </span>,
        ]}
      >
        {products.data.length === 0 ? (
          <EmptyRow colSpan={4}>{tCommon('noResults')}</EmptyRow>
        ) : (
          products.data.map((product) => (
            <AdminRow
              key={product.id}
              className={product.hidden ? 'opacity-60' : undefined}
            >
              <CellLink
                href={`/admin/products/${product.id}`}
                sub={[`#${product.id}`, product.category?.name, product.server]
                  .filter(Boolean)
                  .join(' · ')}
              >
                {product.name}
              </CellLink>
              <Cell>
                <ul className="space-y-0.5 text-xs">
                  {product.plans.map((plan) => (
                    <li key={plan.id} className="whitespace-nowrap">
                      <span className="font-medium tabular-nums">
                        {plan.prices
                          .map((price) => price.formatted)
                          .join(' / ') || tBilling('free')}
                      </span>
                      {plan.type === 'recurring' && plan.billing_unit && (
                        <span className="text-muted-foreground">
                          {' '}
                          {tBilling(`perCycle.${plan.billing_unit}`, {
                            count: plan.billing_period ?? 1,
                          })}
                        </span>
                      )}
                      {plan.type === 'one-time' && (
                        <span className="text-muted-foreground">
                          {' '}
                          {tBilling('oneTime').toLowerCase()}
                        </span>
                      )}
                    </li>
                  ))}
                </ul>
              </Cell>
              <Cell className="tabular-nums">
                {product.active_services_count}
              </Cell>
              <Cell>
                <ProductControls product={product} canUpdate={canUpdate} />
              </Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <ListPagination
        meta={products.meta}
        path="/admin/products"
        params={{ search: query.search, category_id: query.category_id }}
      />
    </>
  )
}
