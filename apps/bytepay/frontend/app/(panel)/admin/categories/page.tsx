import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminCategories,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import type { AdminCategory } from '@/packages/core/types/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { CornerDownRight, FolderTree, ImageIcon } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { deleteCategoryAction } from '../config-actions'
import { CategoryDialog } from './category-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.categories')
  return { title: t('title') }
}

function ordered(categories: AdminCategory[]) {
  const rows: { category: AdminCategory; depth: number }[] = []
  const visit = (parentId: number | null, depth: number) => {
    for (const category of categories.filter(
      (entry) => (entry.parent_id ?? null) === parentId
    )) {
      rows.push({ category, depth })
      visit(category.id, depth + 1)
    }
  }
  visit(null, 0)
  return rows
}

export default async function AdminCategoriesPage() {
  const admin = await requireAdmin('admin.categories.viewAny')
  const [categories, t] = await Promise.all([
    getAdminCategories(),
    getTranslations('admin.categories'),
  ])
  const canEdit = can(admin, 'admin.categories.update')
  const canDelete = can(admin, 'admin.categories.delete')

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.categories.create') && (
            <CategoryDialog category={null} categories={categories} />
          )
        }
      />
      {categories.length === 0 ? (
        <EmptyState icon={FolderTree} title={t('empty')} />
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {ordered(categories).map(({ category, depth }) => (
            <li
              key={category.id}
              className="flex items-center gap-3 px-4 py-3"
              style={{ paddingLeft: `${1 + depth * 1.75}rem` }}
            >
              {depth > 0 && (
                <CornerDownRight className="size-4 shrink-0 text-muted-foreground" />
              )}
              <span className="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/40">
                {category.image_url ? (
                  <img
                    src={category.image_url}
                    alt=""
                    className="size-full object-cover"
                  />
                ) : (
                  <ImageIcon className="size-4 text-muted-foreground" />
                )}
              </span>
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{category.name}</p>
                <p className="truncate font-mono text-xs text-muted-foreground">
                  /{category.slug}
                </p>
              </div>
              <Link
                href={`/admin/products?category_id=${category.id}`}
                className={cn(
                  'hidden shrink-0 text-xs text-muted-foreground hover:text-foreground sm:block'
                )}
              >
                {t('productsCount', { count: category.products_count })}
              </Link>
              <div className="flex shrink-0 gap-1">
                {canEdit && (
                  <CategoryDialog category={category} categories={categories} />
                )}
                {canDelete &&
                  category.products_count === 0 &&
                  !category.children_count && (
                    <DeleteButton
                      compact
                      action={deleteCategoryAction.bind(null, category.id)}
                      title={t('deleteTitle', { name: category.name })}
                      description={t('deleteConfirm')}
                    />
                  )}
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
