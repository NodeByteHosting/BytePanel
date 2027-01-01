import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminKbCategories,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { CornerDownRight, EyeOff, FolderTree } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { deleteKbCategoryAction } from '../../content-actions'
import { categoryTree } from '../kb-utils'
import { KbCategoryDialog } from './kb-category-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.knowledgebase')
  return { title: t('categories') }
}

export default async function KbCategoriesPage() {
  const admin = await requireAdmin('admin.knowledgebase.categories.view')
  const [categories, t, tContent] = await Promise.all([
    getAdminKbCategories(),
    getTranslations('admin.knowledgebase'),
    getTranslations('admin.content'),
  ])
  const canEdit = can(admin, 'admin.knowledgebase.categories.update')
  const canDelete = can(admin, 'admin.knowledgebase.categories.delete')

  return (
    <>
      <PageHeader
        back={{ href: '/admin/knowledgebase', label: t('title') }}
        title={t('categories')}
        description={t('categoriesSubtitle')}
        actions={
          can(admin, 'admin.knowledgebase.categories.create') && (
            <KbCategoryDialog category={null} categories={categories} />
          )
        }
      />
      {categories.length === 0 ? (
        <EmptyState icon={FolderTree} title={t('noCategories')} />
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {categoryTree(categories).map(({ category, depth }) => (
            <li
              key={category.id}
              className="flex items-center gap-3 px-4 py-3"
              style={{ paddingLeft: `${1 + depth * 1.75}rem` }}
            >
              {depth > 0 && (
                <CornerDownRight className="size-4 shrink-0 text-muted-foreground" />
              )}
              <div className="min-w-0 flex-1">
                <p className="flex items-center gap-1.5 truncate font-medium">
                  {!category.is_active && (
                    <EyeOff
                      className="size-3.5 shrink-0 text-muted-foreground"
                      aria-label={tContent('status.draft')}
                    />
                  )}
                  <span
                    className={
                      category.is_active ? undefined : 'text-muted-foreground'
                    }
                  >
                    {category.name}
                  </span>
                </p>
                <p className="truncate font-mono text-xs text-muted-foreground">
                  /help/category/{category.slug}
                </p>
              </div>
              <Link
                href={`/admin/knowledgebase?category=${category.id}`}
                className="hidden shrink-0 text-xs text-muted-foreground hover:text-foreground sm:block"
              >
                {t('articlesCount', { count: category.articles_count })}
              </Link>
              <div className="flex shrink-0 gap-1">
                {canEdit && (
                  <KbCategoryDialog
                    category={category}
                    categories={categories}
                  />
                )}
                {canDelete &&
                  category.articles_count === 0 &&
                  category.children_count === 0 && (
                    <DeleteButton
                      compact
                      action={deleteKbCategoryAction.bind(null, category.id)}
                      title={tContent('deleteTitle', { name: category.name })}
                      description={tContent('deleteConfirm')}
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
