'use client'

import { useMemo, useState } from 'react'

import type { StorageOverview } from '@/packages/core/types/api'
import { Progress } from '@/packages/ui/components/ui/progress'
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@/packages/ui/components/ui/tabs'
import { Database } from 'lucide-react'
import { useTranslations } from 'next-intl'

import { cn } from '@/lib/utils'

import { ConnectPanel } from './connect-panel'
import { FileBrowser } from './file-browser'
import { KeysPanel } from './keys-panel'
import { SettingsPanel } from './settings-panel'
import { StorageContext, bindStorage, formatBytes } from './storage-context'

export function StorageManager({
  serviceId,
  initial,
}: {
  serviceId: number
  initial: StorageOverview
}) {
  const t = useTranslations('storage')
  const [overview, setOverviewState] = useState(initial)
  const call = useMemo(() => bindStorage(serviceId), [serviceId])

  const value = useMemo(
    () => ({
      serviceId,
      overview,
      capabilities: overview.capabilities,
      setOverview: (update: (current: StorageOverview) => StorageOverview) =>
        setOverviewState(update),
      call,
    }),
    [call, overview, serviceId]
  )

  const used = overview.used_bytes
  const percent =
    overview.quota_bytes > 0 && used !== null
      ? Math.min(100, (used / overview.quota_bytes) * 100)
      : 0
  const tabs = [
    'files',
    ...(overview.capabilities.keys ? ['keys'] : []),
    'settings',
    'connect',
  ] as const

  return (
    <StorageContext.Provider value={value}>
      <div className="grid gap-5">
        <section className="flex flex-col gap-4 rounded-xl border border-border/60 bg-card/60 p-4 sm:flex-row sm:items-center">
          <span className="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
            <Database className="size-5" />
          </span>
          <div className="min-w-0 flex-1 space-y-2">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <p className="truncate font-mono text-sm font-semibold">
                {overview.bucket}
              </p>
              <p className="text-xs tabular-nums text-muted-foreground">
                {used === null
                  ? t('usageUnknown')
                  : overview.quota_bytes > 0
                    ? t('usage', {
                        used: formatBytes(used),
                        total: formatBytes(overview.quota_bytes),
                      })
                    : formatBytes(used)}
              </p>
            </div>
            {overview.quota_bytes > 0 && used !== null && (
              <Progress
                value={percent}
                className={cn(
                  percent >= 90 && '[&>div]:bg-destructive',
                  percent >= 70 && percent < 90 && '[&>div]:bg-amber-500'
                )}
              />
            )}
          </div>
        </section>

        <Tabs defaultValue="files" className="gap-4">
          <TabsList className="w-full justify-start overflow-x-auto sm:w-auto">
            {tabs.map((tab) => (
              <TabsTrigger
                key={tab}
                value={tab}
                className="flex-1 sm:flex-none sm:px-5"
              >
                {t(`tabs.${tab}`)}
              </TabsTrigger>
            ))}
          </TabsList>
          <TabsContent value="files">
            <FileBrowser />
          </TabsContent>
          {overview.capabilities.keys && (
            <TabsContent value="keys">
              <KeysPanel />
            </TabsContent>
          )}
          <TabsContent value="settings">
            <SettingsPanel />
          </TabsContent>
          <TabsContent value="connect">
            <ConnectPanel />
          </TabsContent>
        </Tabs>
      </div>
    </StorageContext.Provider>
  )
}
