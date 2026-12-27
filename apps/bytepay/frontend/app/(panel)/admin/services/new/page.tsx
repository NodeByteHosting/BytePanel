import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminServiceOptions,
  getAdminUser,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getTranslations } from 'next-intl/server'

import { ServiceEditor } from '../service-editor'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.manage')
  return { title: t('newService') }
}

type Props = { searchParams: Promise<{ user_id?: string }> }

export default async function NewServicePage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.services.create')
  const userId = parseId((await searchParams).user_id)
  const [options, user, t, tServices] = await Promise.all([
    getAdminServiceOptions(userId ?? undefined),
    userId && can(admin, 'admin.users.viewAny') ? getAdminUser(userId) : null,
    getTranslations('admin.manage'),
    getTranslations('admin.services'),
  ])

  return (
    <>
      <PageHeader
        back={
          user
            ? { href: `/admin/users/${user.id}`, label: user.name }
            : { href: '/admin/services', label: tServices('title') }
        }
        title={t('newService')}
        description={t('newServiceHint')}
      />
      <SectionCard title={t('serviceDetails')}>
        <ServiceEditor
          options={options}
          customer={
            user ? { id: user.id, name: user.name, email: user.email } : null
          }
        />
      </SectionCard>
    </>
  )
}
