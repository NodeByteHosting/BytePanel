import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import { getAdminApiKeys, requireAdmin } from '@/packages/core/lib/server/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { KeySquare, ShieldCheck } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { deleteApiKeyAction } from '../system-actions'
import { ApiKeyDialog } from './api-key-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.apiKeys')
  return { title: t('title') }
}

export default async function ApiKeysPage() {
  const admin = await requireAdmin('admin.api_keys.viewAny')
  const [{ keys, catalog }, t, format] = await Promise.all([
    getAdminApiKeys(),
    getTranslations('admin.apiKeys'),
    getFormatter(),
  ])
  const canEdit = can(admin, 'admin.api_keys.update')
  const canDelete = can(admin, 'admin.api_keys.delete')

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.api_keys.create') && (
            <ApiKeyDialog apiKey={null} catalog={catalog} canSave />
          )
        }
      />
      {keys.length === 0 ? (
        <EmptyState icon={KeySquare} title={t('empty')} />
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {keys.map((key) => (
            <li
              key={key.id}
              className={cn(
                'flex flex-wrap items-center gap-3 px-4 py-3',
                !key.enabled && 'opacity-60'
              )}
            >
              <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                <KeySquare className="size-4" />
              </span>
              <div className="min-w-0 flex-1">
                <p className="flex items-center gap-2 font-medium">
                  <span className="truncate">{key.name}</span>
                  {!key.enabled && (
                    <span className="shrink-0 rounded-full bg-muted px-2 py-0.5 text-[11px] text-muted-foreground">
                      {t('disabled')}
                    </span>
                  )}
                </p>
                <p className="truncate text-xs text-muted-foreground">
                  {[
                    key.last_used_at
                      ? t('lastUsed', {
                          when: format.relativeTime(new Date(key.last_used_at)),
                        })
                      : t('neverUsed'),
                    key.ip_addresses.length
                      ? t('ipLocked', { count: key.ip_addresses.length })
                      : t('anyIp'),
                  ].join(' · ')}
                </p>
              </div>
              <span className="inline-flex shrink-0 items-center gap-1 text-xs text-muted-foreground">
                <ShieldCheck className="size-3.5" />
                {t('permissionCount', { count: key.permissions.length })}
              </span>
              <div className="flex shrink-0 gap-1">
                {canEdit && (
                  <ApiKeyDialog apiKey={key} catalog={catalog} canSave />
                )}
                {canDelete && (
                  <DeleteButton
                    compact
                    action={deleteApiKeyAction.bind(null, key.id)}
                    title={t('deleteTitle', { name: key.name })}
                    description={t('deleteConfirm')}
                  />
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
