import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminKbCategories,
  listAdminKbArticles,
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
import { FilterTabs } from '@/packages/ui/components/panel/filter-tabs'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import {
  ContentStatusBadge,
  contentStatus,
} from '@/packages/ui/components/panel/status-badge'
import { Button } from '@/packages/ui/components/ui/button'
import { FolderTree, Plus } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.knowledgebase')
  return { title: t('title') }
}

const STATUSES = ['published', 'scheduled', 'draft'] as const

type Props = {
  searchParams: Promise<{
    search?: string
    page?: string
    status?: string
    category?: string
  }>
}

export default async function KnowledgebaseAdminPage({ searchParams }: Props) {
  const admin = await requireAdmin()
  const canArticles = can(admin, 'admin.knowledgebase.articles.view')
  const canCategories = can(admin, 'admin.knowledgebase.categories.view')
  if (!canArticles && !canCategories) notFound()

  const query = await searchParams
  const status = STATUSES.find((entry) => entry === query.status)
  const category = parseId(query.category)
  const [articles, categories, t, tContent, tCommon, format] =
    await Promise.all([
      canArticles
        ? listAdminKbArticles({
            search: query.search,
            status,
            category: category ?? undefined,
            page: parseId(query.page) ?? 1,
          })
        : null,
      canCategories ? getAdminKbCategories() : [],
      getTranslations('admin.knowledgebase'),
      getTranslations('admin.content'),
      getTranslations('admin.common'),
      getFormatter(),
    ])
  const categoryName = categories.find((entry) => entry.id === category)?.name

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          <div className="flex flex-wrap gap-2">
            {canCategories && (
              <Button asChild variant="outline" className="rounded-full">
                <Link href="/admin/knowledgebase/categories">
                  <FolderTree className="size-4" />
                  {t('categories')}
                </Link>
              </Button>
            )}
            {can(admin, 'admin.knowledgebase.articles.create') && (
              <Button asChild className="rounded-full">
                <Link href="/admin/knowledgebase/new">
                  <Plus className="size-4" />
                  {t('newArticle')}
                </Link>
              </Button>
            )}
          </div>
        }
      />
      {articles ? (
        <>
          <SearchBar
            path="/admin/knowledgebase"
            value={query.search}
            keep={{ status, category: category ? String(category) : undefined }}
            placeholder={t('searchPlaceholder')}
          />
          {categoryName && (
            <p className="text-sm text-muted-foreground">
              {t('filteredBy', { name: categoryName })}{' '}
              <Link
                href="/admin/knowledgebase"
                className="text-primary hover:underline"
              >
                {t('clearFilter')}
              </Link>
            </p>
          )}
          <FilterTabs
            path="/admin/knowledgebase"
            param="status"
            current={status}
            options={[
              { value: undefined, label: tCommon('all') },
              ...STATUSES.map((entry) => ({
                value: entry,
                label: tContent(`status.${entry}`),
              })),
            ]}
          />
          <AdminTable
            head={[t('article'), t('category'), t('views'), t('updated')]}
          >
            {articles.data.length === 0 ? (
              <EmptyRow colSpan={4}>
                {query.search || status || category
                  ? tCommon('noResults')
                  : t('empty')}
              </EmptyRow>
            ) : (
              articles.data.map((article) => (
                <AdminRow key={article.id}>
                  <CellLink
                    href={`/admin/knowledgebase/${article.id}`}
                    sub={
                      <ContentStatusBadge
                        status={contentStatus(
                          article.is_active,
                          article.published_at,
                          true
                        )}
                      />
                    }
                  >
                    {article.title}
                  </CellLink>
                  <Cell>
                    {article.category ? (
                      <Link
                        href={`/admin/knowledgebase?category=${article.category.id}`}
                        className="hover:text-primary hover:underline"
                      >
                        {article.category.name}
                      </Link>
                    ) : (
                      tCommon('none')
                    )}
                  </Cell>
                  <Cell className="tabular-nums">
                    {format.number(article.view_count)}
                  </Cell>
                  <Cell className="whitespace-nowrap text-muted-foreground">
                    {article.updated_at
                      ? format.dateTime(new Date(article.updated_at), {
                          dateStyle: 'medium',
                        })
                      : tCommon('none')}
                  </Cell>
                </AdminRow>
              ))
            )}
          </AdminTable>
          <ListPagination
            meta={articles.meta}
            path="/admin/knowledgebase"
            params={{
              search: query.search,
              status,
              category: category ? String(category) : undefined,
            }}
          />
        </>
      ) : (
        <p className="text-sm text-muted-foreground">{t('categoriesOnly')}</p>
      )}
    </>
  )
}
