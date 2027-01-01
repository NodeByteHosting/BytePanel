import type { Metadata } from 'next'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminCustomProperties,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { EmptyState } from '@/packages/ui/components/panel/empty-state'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { ListPlus } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { deleteCustomPropertyAction } from '../system-actions'
import { PropertyDialog } from './property-dialog'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.customProperties')
  return { title: t('title') }
}

export default async function CustomPropertiesPage() {
  const admin = await requireAdmin('admin.custom_properties.viewAny')
  const [properties, t] = await Promise.all([
    getAdminCustomProperties(),
    getTranslations('admin.customProperties'),
  ])
  const canEdit = can(admin, 'admin.custom_properties.update')
  const canDelete = can(admin, 'admin.custom_properties.delete')

  return (
    <>
      <PageHeader
        title={t('title')}
        description={t('subtitle')}
        actions={
          can(admin, 'admin.custom_properties.create') && (
            <PropertyDialog property={null} />
          )
        }
      />
      {properties.length === 0 ? (
        <EmptyState icon={ListPlus} title={t('empty')} />
      ) : (
        <ul className="divide-y divide-border/60 overflow-hidden rounded-xl border border-border/60 bg-card/60">
          {properties.map((property) => (
            <li
              key={property.id}
              className="flex flex-wrap items-center gap-3 px-4 py-3"
            >
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-2 font-medium">
                  <span className="truncate">{property.name}</span>
                  {property.required && (
                    <span className="rounded-full bg-primary/10 px-2 py-0.5 text-[11px] font-medium text-primary">
                      {t('flags.required')}
                    </span>
                  )}
                  {property.non_editable && (
                    <span className="rounded-full bg-muted px-2 py-0.5 text-[11px] font-medium text-muted-foreground">
                      {t('locked')}
                    </span>
                  )}
                </p>
                <p className="truncate text-xs text-muted-foreground">
                  <span className="font-mono">{property.key}</span>
                  {' · '}
                  {t(`types.${property.type}`)}
                  {' · '}
                  {t('valuesCount', { count: property.values_count })}
                </p>
              </div>
              <div className="flex shrink-0 gap-1">
                {canEdit && <PropertyDialog property={property} />}
                {canDelete && (
                  <DeleteButton
                    compact
                    action={deleteCustomPropertyAction.bind(null, property.id)}
                    title={t('deleteTitle', { name: property.name })}
                    description={t('deleteConfirm', {
                      count: property.values_count,
                    })}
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
