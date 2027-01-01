import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import { getAdminRole, requireAdmin } from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Lock } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { deleteRoleAction } from '../../config-actions'
import { RoleForm } from '../role-form'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminRole(id)).name } : {}
}

export default async function AdminRolePage({ params }: Props) {
  const admin = await requireAdmin('admin.roles.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [role, t] = await Promise.all([
    getAdminRole(id),
    getTranslations('admin.roles'),
  ])
  const locked = role.protected || role.own
  const readOnly = locked || !can(admin, 'admin.roles.update')

  return (
    <>
      <PageHeader
        back={{ href: '/admin/roles', label: t('title') }}
        title={role.name}
        description={t('staffCount', { count: role.users_count })}
        actions={
          !locked &&
          role.users_count === 0 &&
          can(admin, 'admin.roles.delete') && (
            <DeleteButton
              action={deleteRoleAction.bind(null, role.id)}
              title={t('deleteTitle', { name: role.name })}
              description={t('deleteConfirm')}
              redirectTo="/admin/roles"
            />
          )
        }
      />
      {locked && (
        <div className="flex items-start gap-3 rounded-xl border border-border/60 bg-card/60 px-4 py-3 text-sm">
          <Lock className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
          <p>{role.protected ? t('protectedNotice') : t('ownNotice')}</p>
        </div>
      )}
      {!locked && role.users_count > 0 && can(admin, 'admin.users.viewAny') && (
        <p className="text-xs text-muted-foreground">
          {t('inUse')}{' '}
          <Link
            href="/admin/users?staff=1"
            className="text-primary hover:underline"
          >
            {t('viewStaff')}
          </Link>
        </p>
      )}
      <SectionCard title={t('details')}>
        <RoleForm
          id={role.id}
          name={role.name}
          permissions={role.permissions}
          catalog={role.catalog}
          actorPermissions={admin.permissions}
          readOnly={readOnly}
        />
      </SectionCard>
    </>
  )
}
