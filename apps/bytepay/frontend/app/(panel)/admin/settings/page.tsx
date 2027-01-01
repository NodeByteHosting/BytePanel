import type { Metadata } from 'next'

import {
  getAdminSettings,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { SettingsForm } from './settings-form'
import { SettingsIcon } from './settings-icons'
import { SettingsNav } from './settings-nav'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.settings')
  return { title: t('title') }
}

type Props = { searchParams: Promise<{ tab?: string }> }

export default async function AdminSettingsPage({ searchParams }: Props) {
  const admin = await requireAdmin('admin.settings.view')
  const [settings, t, query] = await Promise.all([
    getAdminSettings(),
    getTranslations('admin.settings'),
    searchParams,
  ])
  const groups = settings.groups.map((group) => ({
    ...group,
    label: t.has(`groups.${group.key}`)
      ? t(`groups.${group.key}`)
      : group.label,
  }))
  const active = groups.find((group) => group.key === query.tab) ?? groups[0]

  return (
    <>
      <PageHeader title={t('title')} description={t('subtitle')} />

      <div className="grid gap-4 lg:grid-cols-[12rem_minmax(0,1fr)] lg:gap-8">
        <SettingsNav
          groups={groups}
          active={active?.key ?? ''}
          label={t('sections')}
        />

        {active && (
          <section className="min-w-0 rounded-2xl border border-border/60 bg-card/60">
            <header className="flex items-start gap-3 border-b border-border/60 px-4 py-4 sm:px-6">
              <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                <SettingsIcon group={active.key} className="size-5" />
              </span>
              <div className="min-w-0">
                <h2 className="font-semibold">{active.label}</h2>
                {t.has(`hints.${active.key}`) && (
                  <p className="text-sm text-muted-foreground">
                    {t(`hints.${active.key}`)}
                  </p>
                )}
              </div>
            </header>
            <div className="p-4 sm:p-6">
              <SettingsForm
                key={active.key}
                group={active}
                canUpdate={settings.can_update}
                email={admin.email}
              />
            </div>
          </section>
        )}
      </div>
    </>
  )
}
