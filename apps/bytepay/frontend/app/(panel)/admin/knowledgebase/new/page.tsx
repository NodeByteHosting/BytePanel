import type { Metadata } from 'next'

import {
  getAdminKbCategories,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { ArticleEditor } from '../article-editor'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.knowledgebase')
  return { title: t('newArticle') }
}

export default async function NewArticlePage() {
  await requireAdmin('admin.knowledgebase.articles.create')
  const [categories, t] = await Promise.all([
    getAdminKbCategories(),
    getTranslations('admin.knowledgebase'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/knowledgebase', label: t('title') }}
        title={t('newArticle')}
        description={categories.length === 0 ? t('needCategory') : undefined}
      />
      <ArticleEditor article={null} categories={categories} canSave />
    </>
  )
}
