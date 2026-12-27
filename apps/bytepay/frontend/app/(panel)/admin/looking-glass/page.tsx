import type { Metadata } from 'next'
import Link from 'next/link'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminLookingGlass,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { Button } from '@/packages/ui/components/ui/button'
import { ArrowUpRight, Radar } from 'lucide-react'
import { getFormatter, getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { deleteLookingGlassAction } from '../system-actions'
import { LocationDialog } from './location-dialog'
import { SyncButton } from './sync-button'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.lookingGlass')
  return { title: t('title') }
}

export default async function AdminLookingGlassPage() {
  const admin = await requireAdmin('admin.looking_glass.viewAny')
  const [locations, t, tPublic, format] = await Promise.all([
    getAdminLookingGlass(),
    getTranslations('admin.lookingGlass'),
    getTranslations('lookingGlass'),
    getFormatter(),
  ])
  const canEdit = can(admin, 'admin.looking_glass.update')
  const live = locations.filter((location) => location.enabled).length

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          <div className="flex flex-wrap gap-2">
            {live > 0 && (
              <Button asChild variant="ghost" className="rounded-full">
                <Link href="/looking-glass" target="_blank">
                  {t('viewPublic')}
                  <ArrowUpRight className="size-4" />
                </Link>
              </Button>
            )}
            {canEdit && <LocationDialog location={null} />}
            {canEdit && <SyncButton />}
          </div>
        }
      />

      {locations.length === 0 ? (
        <EmptyState icon={Radar} title={t('empty')} />
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {locations.map((location) => (
            <li
              key={location.id}
              className="flex flex-wrap items-center gap-3 px-4 py-3"
            >
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-2 font-medium">
                  <span className="truncate">{location.name}</span>
                  <span
                    className={cn(
                      'rounded-full px-2 py-0.5 text-[11px] font-medium',
                      location.enabled
                        ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                        : 'bg-muted text-muted-foreground'
                    )}
                  >
                    {location.enabled ? t('live') : t('hidden')}
                  </span>
                  {!location.ping_url && (
                    <span className="rounded-full bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-600 dark:text-amber-400">
                      {t('needsUrl')}
                    </span>
                  )}
                </p>
                <p className="truncate text-xs text-muted-foreground">
                  {[
                    t(`sources.${location.source}`),
                    location.nodes_count > 0 &&
                      t('nodes', { count: location.nodes_count }),
                    location.services
                      .map((service) => tPublic(`services.${service}`))
                      .join(', '),
                    location.synced_at &&
                      t('syncedAt', {
                        when: format.relativeTime(new Date(location.synced_at)),
                      }),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
              {canEdit && (
                <div className="flex shrink-0 gap-1">
                  <LocationDialog location={location} />
                  <DeleteButton
                    compact
                    action={deleteLookingGlassAction.bind(null, location.id)}
                    title={t('deleteTitle', { name: location.name })}
                    description={t('deleteConfirm')}
                  />
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
