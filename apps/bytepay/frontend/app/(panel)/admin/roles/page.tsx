import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import { listAdminRoles, requireAdmin } from '@/packages/core/lib/server/admin'
import {
  AdminRow,
  AdminTable,
  Cell,
  CellLink,
  EmptyRow,
} from '@/packages/ui/components/admin/admin-table'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { Lock, Plus } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.roles')
  return { title: t('title') }
}

export default async function AdminRolesPage() {
  const admin = await requireAdmin('admin.roles.viewAny')
  const [roles, t] = await Promise.all([
    listAdminRoles(),
    getTranslations('admin.roles'),
  ])

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.roles.create') && (
            <Button asChild className="rounded-full">
              <Link href="/admin/roles/new">
                <Plus className="size-4" />
                {t('new')}
              </Link>
            </Button>
          )
        }
      />
      <AdminTable head={[t('role'), t('access'), t('staff')]}>
        {roles.length === 0 ? (
          <EmptyRow colSpan={3}>{t('empty')}</EmptyRow>
        ) : (
          roles.map((role) => (
            <AdminRow key={role.id}>
              <CellLink
                href={`/admin/roles/${role.id}`}
                sub={
                  role.protected
                    ? t('protected')
                    : role.own
                      ? t('yourRole')
                      : undefined
                }
              >
                <span className="inline-flex items-center gap-1.5">
                  {(role.protected || role.own) && (
                    <Lock className="size-3.5 text-muted-foreground" />
                  )}
                  {role.name}
                </span>
              </CellLink>
              <Cell>
                {role.all ? (
                  <span className="rounded-full bg-amber-500/10 px-2.5 py-0.5 text-xs font-medium text-amber-600 dark:text-amber-400">
                    {t('allPermissions')}
                  </span>
                ) : (
                  <span className="text-muted-foreground">
                    {t('permissionsCount', { count: role.permissions_count })}
                  </span>
                )}
              </Cell>
              <Cell className="tabular-nums">{role.users_count}</Cell>
            </AdminRow>
          ))
        )}
      </AdminTable>
      <p className="text-xs text-muted-foreground">{t('assignHint')}</p>
    </>
  )
}
