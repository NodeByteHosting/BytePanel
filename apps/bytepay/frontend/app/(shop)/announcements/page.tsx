import type { Metadata } from 'next'
import Link from 'next/link'

import {
  listAnnouncements,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { ContentHero } from '@/packages/ui/components/content/content-hero'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { ListPagination } from '@/packages/ui/components/panel/list-pagination'
import { ArrowRight, Megaphone } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('announcements')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ page?: string }> }

export default async function AnnouncementsPage({ searchParams }: Props) {
  const page = parseId((await searchParams).page) ?? 1
  const [announcements, t, format] = await Promise.all([
    listAnnouncements(page),
    getTranslations('announcements'),
    getFormatter(),
  ])

  return (
    <div className="mx-auto max-w-4xl space-y-10">
      <ContentHero
        icon={Megaphone}
        badge={t('badge')}
        title={t('title')}
        subtitle={t('subtitle')}
      />

      {announcements.data.length === 0 ? (
        <EmptyState icon={Megaphone} title={t('empty')} />
      ) : (
        <ol className="relative space-y-4 border-l border-border/60 pl-6">
          {announcements.data.map((announcement) => (
            <li key={announcement.slug} className="relative">
              <span
                aria-hidden
                className="absolute -left-[1.85rem] top-6 size-3 rounded-full border-2 border-background bg-primary"
              />
              <Link
                href={`/announcements/${announcement.slug}`}
                className="group block rounded-2xl border border-border/60 bg-card/60 p-5 transition-colors hover:border-primary/50 hover:bg-card"
              >
                <time
                  dateTime={announcement.published_at}
                  className="text-xs font-medium uppercase tracking-wide text-muted-foreground"
                >
                  {format.dateTime(new Date(announcement.published_at), {
                    dateStyle: 'long',
                  })}
                </time>
                <h2 className="mt-1 text-lg font-semibold group-hover:text-primary">
                  {announcement.title}
                </h2>
                {announcement.description && (
                  <p className="mt-1 line-clamp-3 text-sm text-muted-foreground">
                    {announcement.description}
                  </p>
                )}
                <span className="mt-3 inline-flex items-center gap-1 text-sm font-medium text-primary">
                  {t('readMore')}
                  <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" />
                </span>
              </Link>
            </li>
          ))}
        </ol>
      )}

      <ListPagination meta={announcements.meta} path="/announcements" />
    </div>
  )
}
