import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminAnnouncement,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { AnnouncementEditor } from '../announcement-editor'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminAnnouncement(id)).title } : {}
}

export default async function AnnouncementPage({ params }: Props) {
  const admin = await requireAdmin('admin.announcements.view')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [announcement, t] = await Promise.all([
    getAdminAnnouncement(id),
    getTranslations('admin.announcements'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/announcements', label: t('title') }}
        title={announcement.title}
      />
      <AnnouncementEditor
        announcement={announcement}
        canSave={can(admin, 'admin.announcements.update')}
        canDelete={can(admin, 'admin.announcements.delete')}
      />
    </>
  )
}
