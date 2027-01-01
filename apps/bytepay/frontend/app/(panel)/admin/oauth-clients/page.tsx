import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminOauthClients,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { LockKeyhole } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { deleteOauthClientAction } from '../system-actions'
import {
  OauthClientDialog,
  RegenerateSecretButton,
} from './oauth-client-actions'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.oauthClients')
  return { title: t('title') }
}

export default async function OauthClientsPage() {
  const admin = await requireAdmin('admin.oauth_clients.viewAny')
  const [clients, t] = await Promise.all([
    getAdminOauthClients(),
    getTranslations('admin.oauthClients'),
  ])
  const canEdit = can(admin, 'admin.oauth_clients.update')
  const canDelete = can(admin, 'admin.oauth_clients.delete')

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.oauth_clients.create') && (
            <OauthClientDialog client={null} />
          )
        }
      />
      {clients.length === 0 ? (
        <EmptyState icon={LockKeyhole} title={t('empty')} />
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {clients.map((client) => (
            <li key={client.id} className="flex items-center gap-3 px-4 py-3">
              <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                <LockKeyhole className="size-4" />
              </span>
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{client.name}</p>
                <p className="truncate font-mono text-xs text-muted-foreground">
                  {client.redirect_uris[0] ?? client.id}
                  {client.redirect_uris.length > 1 &&
                    ` +${client.redirect_uris.length - 1}`}
                </p>
              </div>
              <div className="flex shrink-0 gap-1">
                {canEdit && <RegenerateSecretButton client={client} />}
                {canEdit && <OauthClientDialog client={client} />}
                {canDelete && (
                  <DeleteButton
                    compact
                    action={deleteOauthClientAction.bind(null, client.id)}
                    title={t('deleteTitle', { name: client.name })}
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
