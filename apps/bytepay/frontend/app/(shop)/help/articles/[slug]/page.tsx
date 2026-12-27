import type { Metadata } from 'next'
import Link from 'next/link'

import { getKbArticle } from '@/packages/core/lib/server/client-area'
import {
  Breadcrumbs,
  RichContent,
} from '@/packages/ui/components/content/content-hero'
import { StillStuck } from '@/packages/ui/components/content/kb'
import { ArrowLeft, ArrowRight, Eye } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

type Props = { params: Promise<{ slug: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const article = await getKbArticle((await params).slug)
  return { title: article.title, description: article.summary }
}

export default async function HelpArticlePage({ params }: Props) {
  const { slug } = await params
  const [article, t, format] = await Promise.all([
    getKbArticle(slug),
    getTranslations('help'),
    getFormatter(),
  ])
  const updated = article.updated_at ?? article.published_at

  return (
    <div className="mx-auto max-w-3xl space-y-8">
      <Breadcrumbs
        items={[
          { href: '/help', label: t('title') },
          ...(article.category_parent
            ? [
                {
                  href: `/help/category/${article.category_parent.slug}`,
                  label: article.category_parent.name,
                },
              ]
            : []),
          ...(article.category
            ? [
                {
                  href: `/help/category/${article.category.slug}`,
                  label: article.category.name,
                },
              ]
            : []),
        ]}
      />

      <article className="space-y-6">
        <header className="space-y-3 border-b border-border/60 pb-6">
          <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">
            {article.title}
          </h1>
          <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
            {updated && (
              <span>
                {t('updated', {
                  date: format.dateTime(new Date(updated), {
                    dateStyle: 'medium',
                  }),
                })}
              </span>
            )}
            <span className="inline-flex items-center gap-1">
              <Eye className="size-3.5" />
              {t('views', { count: article.views })}
            </span>
          </p>
        </header>
        <RichContent html={article.html} />
      </article>

      {(article.previous || article.next) && (
        <nav
          className="grid gap-3 sm:grid-cols-2"
          aria-label={t('moreArticles')}
        >
          {article.previous ? (
            <Link
              href={`/help/articles/${article.previous.slug}`}
              className="group rounded-xl border border-border/60 bg-card/60 p-4 transition-colors hover:border-primary/50"
            >
              <span className="flex items-center gap-1 text-xs text-muted-foreground">
                <ArrowLeft className="size-3.5" />
                {t('previous')}
              </span>
              <span className="mt-1 block font-medium group-hover:text-primary">
                {article.previous.title}
              </span>
            </Link>
          ) : (
            <span className="hidden sm:block" />
          )}
          {article.next && (
            <Link
              href={`/help/articles/${article.next.slug}`}
              className="group rounded-xl border border-border/60 bg-card/60 p-4 text-right transition-colors hover:border-primary/50"
            >
              <span className="flex items-center justify-end gap-1 text-xs text-muted-foreground">
                {t('next')}
                <ArrowRight className="size-3.5" />
              </span>
              <span className="mt-1 block font-medium group-hover:text-primary">
                {article.next.title}
              </span>
            </Link>
          )}
        </nav>
      )}

      <StillStuck />
    </div>
  )
}
