import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminKbArticle,
  getAdminKbCategories,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { ArticleEditor } from '../article-editor'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminKbArticle(id)).title } : {}
}

export default async function ArticlePage({ params }: Props) {
  const admin = await requireAdmin('admin.knowledgebase.articles.view')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [article, categories, t] = await Promise.all([
    getAdminKbArticle(id),
    getAdminKbCategories(),
    getTranslations('admin.knowledgebase'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/knowledgebase', label: t('title') }}
        title={article.title}
        description={article.category?.name}
      />
      <ArticleEditor
        article={article}
        categories={categories}
        canSave={can(admin, 'admin.knowledgebase.articles.update')}
        canDelete={can(admin, 'admin.knowledgebase.articles.delete')}
      />
    </>
  )
}
