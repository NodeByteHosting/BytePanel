'use client'

import { useState } from 'react'

import { categoryLook } from '@/packages/core/lib/category-look'
import type { PanelDetail } from '@/packages/core/types/api'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import { Skeleton } from '@/packages/ui/components/ui/skeleton'
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@/packages/ui/components/ui/tabs'
import { AlertTriangle } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

import { ServerConsole } from './server-console'
import {
  ActionCard,
  DetailList,
  LinkCard,
  PowerControls,
  StatusDot,
  UsageTile,
  useServicePanel,
} from './server-panel'
import { VncConsole } from './vnc-console'

const TABS = ['storage', 'overview', 'console', 'manage', 'billing'] as const
export type ServiceTab = (typeof TABS)[number]

const ADDRESS_LABELS = /connection|ipv4|ip address|address|hostname|host/i

interface ServiceViewProps {
  serviceId: number
  category: { slug: string; name: string } | null
  productName: string
  live: boolean
  statusBadge: React.ReactNode
  legacyDetails: PanelDetail[]
  facts: React.ReactNode
  overviewExtra: React.ReactNode
  storage?: React.ReactNode
  legacyManage: React.ReactNode
  billing: React.ReactNode
  initialTab: ServiceTab
}

export function ServiceView({
  serviceId,
  category,
  productName,
  live,
  statusBadge,
  legacyDetails,
  facts,
  overviewExtra,
  storage,
  legacyManage,
  billing,
  initialTab,
}: ServiceViewProps) {
  const t = useTranslations('services.detail')
  const tPanel = useTranslations('serverPanel')
  const [tab, setTab] = useState<ServiceTab>(initialTab)
  const { loaded, loading, unavailable, error, afterChange } = useServicePanel(
    serviceId,
    live
  )

  const look = categoryLook(category?.slug, category?.name, productName)
  const Icon = look.icon
  const details = loaded ? loaded.details : legacyDetails
  const address =
    details.find(
      (detail) => detail.copy && ADDRESS_LABELS.test(detail.label)
    ) ??
    details.find((detail) => detail.copy) ??
    null
  const manageItems = loaded ? loaded.links.length + loaded.actions.length : 0

  const changeTab = (next: string) => {
    setTab(next as ServiceTab)
    const url = new URL(window.location.href)
    if (next === 'overview') url.searchParams.delete('tab')
    else url.searchParams.set('tab', next)
    window.history.replaceState(null, '', url)
  }

  return (
    <div className="space-y-6">
      <section className="relative overflow-hidden rounded-2xl border border-border/60 bg-card/40">
        <div
          aria-hidden
          className={cn(
            'absolute inset-0 bg-linear-to-br opacity-60',
            look.gradient
          )}
        />
        <div className="relative flex flex-col gap-5 p-5 sm:p-6 lg:flex-row lg:items-center">
          <div className="flex min-w-0 flex-1 items-center gap-4">
            <span className="flex size-14 shrink-0 items-center justify-center rounded-2xl border border-white/10 bg-background/40 backdrop-blur-sm">
              <Icon className={cn('size-7', look.color)} />
            </span>
            <div className="min-w-0 space-y-1.5">
              <div className="flex items-center gap-2 text-sm font-medium">
                {loaded ? (
                  <>
                    <StatusDot state={loaded.status.state} />
                    {loaded.status.label ??
                      tPanel(`state.${loaded.status.state}`)}
                  </>
                ) : loading ? (
                  <Skeleton className="h-4 w-24" />
                ) : (
                  statusBadge
                )}
              </div>
              {address ? (
                <div className="flex min-w-0 items-center gap-1.5">
                  <code className="truncate font-mono text-base font-semibold sm:text-lg">
                    {address.value}
                  </code>
                  <CopyButton value={address.value} />
                </div>
              ) : loading ? (
                <Skeleton className="h-6 w-48" />
              ) : (
                <p className="truncate text-sm text-muted-foreground">
                  {productName}
                </p>
              )}
            </div>
          </div>
          {loaded && loaded.power.length > 0 && (
            <PowerControls
              serviceId={serviceId}
              signals={loaded.power}
              state={loaded.status.state}
              onSent={afterChange}
            />
          )}
        </div>
        {unavailable && (
          <div className="relative border-t border-border/60 px-5 py-3 text-sm text-muted-foreground sm:px-6">
            <p className="flex items-center gap-2">
              <AlertTriangle className="size-4 shrink-0 text-amber-500" />
              {tPanel('unavailable')}
            </p>
            {error && (
              <p className="mt-2 break-words font-mono text-xs text-amber-600 dark:text-amber-400">
                {error}
              </p>
            )}
          </div>
        )}
      </section>

      {facts}

      <Tabs value={tab} onValueChange={changeTab} className="gap-5">
        <TabsList className="w-full justify-start sm:w-auto">
          {TABS.filter(
            (value) =>
              (value !== 'console' || loaded?.console) &&
              (value !== 'storage' || storage)
          ).map((value) => (
            <TabsTrigger
              key={value}
              value={value}
              className="flex-1 sm:flex-none sm:px-5"
            >
              {t(`tabs.${value}`)}
            </TabsTrigger>
          ))}
        </TabsList>

        {storage && <TabsContent value="storage">{storage}</TabsContent>}

        <TabsContent value="overview" className="space-y-6">
          {loading && (
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-28 rounded-xl" />
              ))}
            </div>
          )}
          {loaded && loaded.usage.length > 0 && (
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-3">
              {loaded.usage.map((usage) => (
                <UsageTile key={usage.key} usage={usage} />
              ))}
            </div>
          )}
          {details.length > 0 && (
            <section className="rounded-xl border border-border/60 bg-card/60 p-5">
              <h2 className="mb-4 text-sm font-semibold">
                {tPanel('details')}
              </h2>
              <DetailList details={details} />
            </section>
          )}
          {overviewExtra}
        </TabsContent>

        <TabsContent value="manage">
          {loaded && manageItems > 0 ? (
            <div className="grid gap-3 sm:grid-cols-2">
              {loaded.links.map((link) => (
                <LinkCard key={link.url} label={link.label} url={link.url} />
              ))}
              {loaded.actions.map((action) => (
                <ActionCard
                  key={action.id}
                  serviceId={serviceId}
                  action={action}
                  onDone={afterChange}
                />
              ))}
            </div>
          ) : !live && legacyManage ? (
            legacyManage
          ) : loading ? (
            <div className="grid gap-3 sm:grid-cols-2">
              {[0, 1, 2, 3].map((i) => (
                <Skeleton key={i} className="h-20 rounded-xl" />
              ))}
            </div>
          ) : (
            <p className="rounded-xl border border-dashed border-border/80 px-6 py-10 text-center text-sm text-muted-foreground">
              {t('noManage')}
            </p>
          )}
        </TabsContent>

        {loaded?.console && (
          <TabsContent value="console">
            {loaded.console_type === 'vnc' ? (
              <VncConsole serviceId={serviceId} />
            ) : (
              <ServerConsole
                serviceId={serviceId}
                online={
                  loaded.status.state !== 'stopped' &&
                  loaded.status.state !== 'offline'
                }
              />
            )}
          </TabsContent>
        )}

        <TabsContent value="billing">{billing}</TabsContent>
      </Tabs>
    </div>
  )
}
