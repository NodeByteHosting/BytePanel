import type { Metadata } from 'next'

import { getNotificationPreferences } from '@/packages/core/lib/server/client-area'
import { SectionCard } from '@/packages/ui/components/panel/section-card'
import { getTranslations } from 'next-intl/server'

import { PreferencesForm } from './preferences-form'
import { PushSettings } from './push-settings'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('account.notifications')
  return { title: t('title') }
}

export default async function NotificationsPage() {
  const [preferences, t] = await Promise.all([
    getNotificationPreferences(),
    getTranslations('account.notifications'),
  ])

  return (
    <div className="space-y-6">
      <PushSettings />
      <SectionCard title={t('title')} description={t('description')}>
        <PreferencesForm initial={preferences} />
      </SectionCard>
    </div>
  )
}
