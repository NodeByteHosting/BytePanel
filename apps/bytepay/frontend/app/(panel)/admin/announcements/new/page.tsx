import type { Metadata } from 'next'

import { requireAdmin } from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { AnnouncementEditor } from '../announcement-editor'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.announcements')
  return { title: t('new') }
}

export default async function NewAnnouncementPage() {
  await requireAdmin('admin.announcements.create')
  const t = await getTranslations('admin.announcements')

  return (
    <>
      <PageHeader
        back={{ href: '/admin/announcements', label: t('title') }}
        title={t('new')}
      />
      <AnnouncementEditor announcement={null} canSave />
    </>
  )
}
