import type { Metadata } from 'next'
import Link from 'next/link'

import { getKnowledgebase } from '@/packages/core/lib/server/client-area'
import { ContentHero } from '@/packages/ui/components/content/content-hero'
import { ArticleRow, StillStuck } from '@/packages/ui/components/content/kb'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { Input } from '@/packages/ui/components/ui/input'
import { BookOpen, Search, SearchX } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('help')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ search?: string }> }

export default async function HelpPage({ searchParams }: Props) {
  const { search } = await searchParams
  const query = search?.trim() ?? ''
  const [data, t] = await Promise.all([
    getKnowledgebase(query),
    getTranslations('help'),
  ])

  return (
    <div className="mx-auto max-w-6xl space-y-10">
      <ContentHero
        icon={BookOpen}
        badge={t('badge')}
        title={t('title')}
        subtitle={t('subtitle')}
      >
        <form action="/help" method="get" className="relative pt-2">
          <Search className="pointer-events-none absolute left-4 top-1/2 mt-1 size-5 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            name="search"
            defaultValue={query}
            placeholder={t('searchPlaceholder')}
            aria-label={t('searchPlaceholder')}
            className="h-13 rounded-2xl bg-background/80 pl-12 text-base shadow-sm"
          />
        </form>
      </ContentHero>

      {data.results !== null ? (
        <section className="space-y-4">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="text-lg font-semibold">
              {t('resultsFor', { query })}
            </h2>
            <Link href="/help" className="text-sm text-primary hover:underline">
              {t('clearSearch')}
            </Link>
          </div>
          {data.results.length === 0 ? (
            <EmptyState
              icon={SearchX}
              title={t('noResults')}
              action={
                <p className="max-w-sm text-sm text-muted-foreground">
                  {t('noResultsHint')}
                </p>
              }
            />
          ) : (
            <div className="grid gap-3 md:grid-cols-2">
              {data.results.map((article) => (
                <ArticleRow key={article.slug} article={article} />
              ))}
            </div>
          )}
        </section>
      ) : data.categories.length === 0 ? (
        <EmptyState icon={BookOpen} title={t('empty')} />
      ) : (
        <>
          <section className="space-y-4">
            <h2 className="text-lg font-semibold">{t('browse')}</h2>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {data.categories.map((category) => (
                <div
                  key={category.slug}
                  className="group relative flex flex-col rounded-2xl border border-border/60 bg-card/60 p-5 transition-colors hover:border-primary/50"
                >
                  <Link
                    href={`/help/category/${category.slug}`}
                    className="font-semibold after:absolute after:inset-0 group-hover:text-primary"
                  >
                    {category.name}
                  </Link>
                  {category.description && (
                    <p className="mt-1 line-clamp-2 text-sm text-muted-foreground">
                      {category.description}
                    </p>
                  )}
                  <p className="mt-3 text-xs text-muted-foreground">
                    {t('articlesCount', {
                      count:
                        category.articles_count +
                        category.children.reduce(
                          (sum, child) => sum + child.articles_count,
                          0
                        ),
                    })}
                  </p>
                  {category.children.length > 0 && (
                    <div className="relative z-10 mt-3 flex flex-wrap gap-1.5">
                      {category.children.map((child) => (
                        <Link
                          key={child.slug}
                          href={`/help/category/${child.slug}`}
                          className="rounded-full border border-border/60 px-2.5 py-0.5 text-xs text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground"
                        >
                          {child.name}
                        </Link>
                      ))}
                    </div>
                  )}
                </div>
              ))}
            </div>
          </section>

          {data.popular.length > 0 && (
            <section className="space-y-4">
              <h2 className="text-lg font-semibold">{t('popular')}</h2>
              <div className="grid gap-3 md:grid-cols-2">
                {data.popular.map((article) => (
                  <ArticleRow key={article.slug} article={article} />
                ))}
              </div>
            </section>
          )}
        </>
      )}

      <StillStuck />
    </div>
  )
}
