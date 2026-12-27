import type React from 'react'

import { getPanelConfig } from '@/packages/core/lib/server/auth'
import { AccountTabs } from '@/packages/ui/components/panel/account-tabs'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

export default async function AccountLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const [t, config] = await Promise.all([
    getTranslations('account'),
    getPanelConfig().catch(() => null),
  ])

  return (
    <div className="mx-auto max-w-4xl space-y-6">
      <PageHeader title={t('title')} description={t('subtitle')} />
      <AccountTabs
        discord={!!config?.features?.discord_link}
        affiliate={!!config?.features?.affiliates}
      />
      {children}
    </div>
  )
}
