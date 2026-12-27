import Link from 'next/link'

import type { KbArticleSummary } from '@/packages/core/types/api'
import { Button } from '@/packages/ui/components/ui/button'
import { ArrowRight, FileText, LifeBuoy } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export function ArticleRow({ article }: { article: KbArticleSummary }) {
  return (
    <Link
      href={`/help/articles/${article.slug}`}
      className="group flex items-start gap-3 rounded-xl border border-border/60 bg-card/60 p-4 transition-colors hover:border-primary/50 hover:bg-card"
    >
      <FileText className="mt-0.5 size-4 shrink-0 text-primary" />
      <div className="min-w-0 flex-1">
        <p className="font-medium group-hover:text-primary">{article.title}</p>
        {article.summary && (
          <p className="mt-1 line-clamp-2 text-sm text-muted-foreground">
            {article.summary}
          </p>
        )}
        {article.category && (
          <p className="mt-2 text-xs text-muted-foreground">
            {article.category.name}
          </p>
        )}
      </div>
      <ArrowRight className="mt-0.5 size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
    </Link>
  )
}

export async function StillStuck() {
  const t = await getTranslations('help')
  return (
    <section className="flex flex-col items-start gap-4 rounded-2xl border border-border/60 bg-card/60 p-6 sm:flex-row sm:items-center">
      <span className="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
        <LifeBuoy className="size-5" />
      </span>
      <div className="flex-1">
        <p className="font-semibold">{t('stuckTitle')}</p>
        <p className="text-sm text-muted-foreground">{t('stuckText')}</p>
      </div>
      <Button asChild className="rounded-full">
        <Link href="/tickets/new">{t('openTicket')}</Link>
      </Button>
    </section>
  )
}
