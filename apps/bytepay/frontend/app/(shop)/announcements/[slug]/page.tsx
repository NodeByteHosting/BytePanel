import type { Metadata } from 'next'

import { getAnnouncement } from '@/packages/core/lib/server/client-area'
import {
  Breadcrumbs,
  RichContent,
} from '@/packages/ui/components/content/content-hero'
import { getFormatter, getTranslations } from 'next-intl/server'

type Props = { params: Promise<{ slug: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const announcement = await getAnnouncement((await params).slug)
  return {
    title: announcement.title,
    description: announcement.description || undefined,
  }
}

export default async function AnnouncementPage({ params }: Props) {
  const { slug } = await params
  const [announcement, t, format] = await Promise.all([
    getAnnouncement(slug),
    getTranslations('announcements'),
    getFormatter(),
  ])

  return (
    <div className="mx-auto max-w-3xl space-y-8">
      <Breadcrumbs
        items={[
          { href: '/announcements', label: t('title') },
          { label: announcement.title },
        ]}
      />
      <article className="space-y-6">
        <header className="space-y-3 border-b border-border/60 pb-6">
          <time
            dateTime={announcement.published_at}
            className="text-sm font-medium text-primary"
          >
            {format.dateTime(new Date(announcement.published_at), {
              dateStyle: 'long',
            })}
          </time>
          <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">
            {announcement.title}
          </h1>
          {announcement.description && (
            <p className="text-lg text-muted-foreground">
              {announcement.description}
            </p>
          )}
        </header>
        <RichContent html={announcement.html} />
      </article>
    </div>
  )
}
