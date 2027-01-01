import type { Metadata } from 'next'

import {
  getAdminRoleOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getTranslations } from 'next-intl/server'

import { RoleForm } from '../role-form'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.roles')
  return { title: t('new') }
}

export default async function NewRolePage() {
  const admin = await requireAdmin('admin.roles.create')
  const [{ catalog }, t] = await Promise.all([
    getAdminRoleOptions(),
    getTranslations('admin.roles'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/roles', label: t('title') }}
        title={t('new')}
      />
      <SectionCard title={t('details')}>
        <RoleForm
          id={null}
          name=""
          permissions={[]}
          catalog={catalog}
          actorPermissions={admin.permissions}
          readOnly={false}
        />
      </SectionCard>
    </>
  )
}
