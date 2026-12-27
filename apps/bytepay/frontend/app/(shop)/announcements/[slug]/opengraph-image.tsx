import { getAnnouncement } from '@/packages/core/lib/server/client-area'
import { ogCard } from '@/packages/ui/og/og-card'
import { getFormatter, getTranslations } from 'next-intl/server'

export const alt = 'NodeByte announcement'
export const size = { width: 1200, height: 630 }
export const contentType = 'image/png'

type Props = { params: Promise<{ slug: string }> }

export default async function Image({ params }: Props) {
  const { slug } = await params
  const [announcement, t, format] = await Promise.all([
    getAnnouncement(slug).catch(() => null),
    getTranslations('announcements'),
    getFormatter(),
  ])
  if (!announcement)
    return ogCard({
      eyebrow: t('badge'),
      title: t('title'),
      subtitle: t('subtitle'),
    })

  return ogCard({
    eyebrow: t('title'),
    title: announcement.title,
    subtitle: announcement.description,
    chips: [
      format.dateTime(new Date(announcement.published_at), {
        dateStyle: 'long',
      }),
    ],
  })
}
