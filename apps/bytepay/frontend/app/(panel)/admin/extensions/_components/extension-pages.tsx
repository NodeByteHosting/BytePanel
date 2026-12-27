import Link from 'next/link'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminExtension,
  getAdminExtensionSchema,
  getAdminExtensions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import type {
  AdminExtensionInfo,
  ExtensionKind,
} from '@/packages/core/types/admin'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { Button } from '@/packages/ui/components/ui/button'
import { ChevronRight, Plus, Puzzle } from 'lucide-react'
import { getTranslations } from 'next-intl/server'

import { cn } from '@/lib/utils'

import { deleteExtensionAction } from '../../config-actions'
import { ExtensionForm } from './extension-form'
import { InstallButton } from './install-button'

const RESOURCE = {
  gateway: 'gateways',
  server: 'servers',
  other: 'extensions',
} as const
const BASE_PATH = {
  gateway: '/admin/gateways',
  server: '/admin/servers',
  other: '/admin/extensions',
} as const

const permission = (type: ExtensionKind, action: string) =>
  `admin.${RESOURCE[type]}.${action}`

function ExtensionIcon({
  info,
  className,
}: {
  info: Pick<AdminExtensionInfo, 'icon' | 'display_name'>
  className?: string
}) {
  return (
    <span
      className={cn(
        'flex size-11 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-border/60 bg-muted/60',
        className
      )}
    >
      {info.icon ? (
        <img src={info.icon} alt="" className="size-full object-cover" />
      ) : (
        <Puzzle className="size-5 text-muted-foreground" />
      )}
    </span>
  )
}

export async function extensionTitle(type: ExtensionKind) {
  const t = await getTranslations('admin.extensions')
  return t(`titles.${type}`)
}

export async function ExtensionListPage({ type }: { type: ExtensionKind }) {
  const admin = await requireAdmin(permission(type, 'viewAny'))
  const [data, t] = await Promise.all([
    getAdminExtensions(type),
    getTranslations('admin.extensions'),
  ])
  const canCreate = can(
    admin,
    permission(type, type === 'other' ? 'install' : 'create')
  )
  const base = BASE_PATH[type]

  return (
    <>
      <PageHeader
        title={t(`titles.${type}`)}
        description={t(`subtitles.${type}`)}
      />

      {data.installed.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border/80 px-6 py-10 text-center text-sm text-muted-foreground">
          {t(`empty.${type}`)}
        </p>
      ) : (
        <div className="grid gap-3 md:grid-cols-2">
          {data.installed.map((item) => (
            <Link
              key={item.id}
              href={`${base}/${item.id}`}
              className="group flex items-center gap-4 rounded-xl border border-border/60 bg-card/60 p-4 transition-colors hover:border-primary/50 hover:bg-card"
            >
              <ExtensionIcon info={item} />
              <div className="min-w-0 flex-1">
                <p className="flex items-center gap-2 font-medium">
                  <span className="truncate">{item.name}</span>
                  <span
                    className={cn(
                      'shrink-0 rounded-full px-2 py-0.5 text-[11px] font-medium',
                      item.enabled
                        ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                        : 'bg-muted text-muted-foreground'
                    )}
                  >
                    {item.enabled ? t('on') : t('off')}
                  </span>
                </p>
                <p className="truncate text-xs text-muted-foreground">
                  {[
                    item.display_name,
                    item.version && `v${item.version}`,
                    item.products_count !== null &&
                      t('productsCount', { count: item.products_count }),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
              <ChevronRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
            </Link>
          ))}
        </div>
      )}

      {canCreate && data.available.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-sm font-semibold">{t(`add.${type}`)}</h2>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {data.available.map((item) => (
              <div
                key={item.extension}
                className="flex flex-col gap-3 rounded-xl border border-dashed border-border/80 p-4"
              >
                <div className="flex items-center gap-3">
                  <ExtensionIcon info={item} className="size-9" />
                  <div className="min-w-0">
                    <p className="truncate font-medium">{item.display_name}</p>
                    {item.author && (
                      <p className="truncate text-xs text-muted-foreground">
                        {t('by', { author: item.author })}
                      </p>
                    )}
                  </div>
                </div>
                {item.description && (
                  <p className="line-clamp-2 text-xs text-muted-foreground">
                    {item.description}
                  </p>
                )}
                {type === 'other' ? (
                  <InstallButton
                    extension={item.extension}
                    name={item.display_name}
                  />
                ) : (
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="mt-auto self-start rounded-full"
                  >
                    <Link
                      href={`${base}/new?extension=${encodeURIComponent(item.extension)}`}
                    >
                      <Plus className="size-3.5" />
                      {t('setUp')}
                    </Link>
                  </Button>
                )}
              </div>
            ))}
          </div>
        </section>
      )}
    </>
  )
}

export async function ExtensionNewPage({
  type,
  extension,
}: {
  type: ExtensionKind
  extension: string | undefined
}) {
  if (type === 'other' || !extension) notFound()
  await requireAdmin(permission(type, 'create'))

  const [list, fields, t] = await Promise.all([
    getAdminExtensions(type),
    getAdminExtensionSchema(type, extension),
    getTranslations('admin.extensions'),
  ])
  const info = list.available.find((item) => item.extension === extension)
  if (!info) notFound()

  return (
    <>
      <PageHeader
        back={{ href: BASE_PATH[type], label: t(`titles.${type}`) }}
        title={t(`new.${type}`, { name: info.display_name })}
        description={info.description ?? undefined}
      />
      <SectionCard title={info.display_name}>
        <ExtensionForm
          type={type}
          extension={extension}
          id={null}
          name={info.display_name}
          enabled
          fields={fields}
          testable={false}
          canSave
          basePath={BASE_PATH[type]}
        />
      </SectionCard>
    </>
  )
}

export async function ExtensionDetailPage({
  type,
  id: rawId,
}: {
  type: ExtensionKind
  id: string
}) {
  const admin = await requireAdmin(permission(type, 'viewAny'))
  const id = parseId(rawId)
  if (!id) notFound()

  const [item, t] = await Promise.all([
    getAdminExtension(type, id),
    getTranslations('admin.extensions'),
  ])
  const canDelete =
    can(admin, permission(type, 'delete')) && !item.products_count

  return (
    <>
      <PageHeader
        back={{ href: BASE_PATH[type], label: t(`titles.${type}`) }}
        title={item.name}
        description={[
          item.display_name,
          item.version && `v${item.version}`,
          item.products_count !== null &&
            t('productsCount', { count: item.products_count }),
        ]
          .filter(Boolean)
          .join(' · ')}
        actions={
          canDelete && (
            <DeleteButton
              action={deleteExtensionAction.bind(null, type, item.id)}
              title={t('deleteTitle', { name: item.name })}
              description={t(`deleteConfirm.${type}`)}
              redirectTo={BASE_PATH[type]}
            />
          )
        }
      />
      {type === 'server' && !!item.products_count && (
        <p className="text-xs text-muted-foreground">{t('inUse')}</p>
      )}
      <SectionCard title={item.display_name}>
        <ExtensionForm
          type={type}
          extension={item.extension}
          id={item.id}
          name={item.name}
          enabled={item.enabled}
          fields={item.fields}
          testable={item.testable}
          canSave={can(admin, permission(type, 'update'))}
          basePath={BASE_PATH[type]}
        />
      </SectionCard>
    </>
  )
}
