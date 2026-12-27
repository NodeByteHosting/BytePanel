import type { Metadata } from 'next'
import Link from 'next/link'

import { getKbCategory } from '@/packages/core/lib/server/client-area'
import { Breadcrumbs } from '@/packages/ui/components/content/content-hero'
import { ArticleRow, StillStuck } from '@/packages/ui/components/content/kb'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { FolderOpen } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

type Props = { params: Promise<{ slug: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const category = await getKbCategory((await params).slug)
  return {
    title: category.name,
    description: category.description ?? undefined,
  }
}

export default async function HelpCategoryPage({ params }: Props) {
  const { slug } = await params
  const [category, t] = await Promise.all([
    getKbCategory(slug),
    getTranslations('help'),
  ])

  return (
    <div className="mx-auto max-w-4xl space-y-8">
      <Breadcrumbs
        items={[
          { href: '/help', label: t('title') },
          ...(category.parent
            ? [
                {
                  href: `/help/category/${category.parent.slug}`,
                  label: category.parent.name,
                },
              ]
            : []),
          { label: category.name },
        ]}
      />
      <header className="space-y-2">
        <h1 className="text-3xl font-bold tracking-tight">{category.name}</h1>
        {category.description && (
          <p className="text-lg text-muted-foreground">
            {category.description}
          </p>
        )}
      </header>

      {category.children.length > 0 && (
        <div className="grid gap-3 sm:grid-cols-2">
          {category.children.map((child) => (
            <Link
              key={child.slug}
              href={`/help/category/${child.slug}`}
              className="flex items-center gap-3 rounded-xl border border-border/60 bg-card/60 p-4 transition-colors hover:border-primary/50"
            >
              <FolderOpen className="size-4 shrink-0 text-primary" />
              <span className="flex-1 font-medium">{child.name}</span>
              <span className="text-xs text-muted-foreground">
                {t('articlesCount', { count: child.articles_count })}
              </span>
            </Link>
          ))}
        </div>
      )}

      {category.articles.length === 0 ? (
        category.children.length === 0 && (
          <EmptyState icon={FolderOpen} title={t('emptyCategory')} />
        )
      ) : (
        <div className="grid gap-3">
          {category.articles.map((article) => (
            <ArticleRow key={article.slug} article={article} />
          ))}
        </div>
      )}

      <StillStuck />
    </div>
  )
}
