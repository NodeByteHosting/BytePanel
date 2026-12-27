import type { Metadata } from 'next'

import { getSecurity } from '@/packages/core/lib/server/client-area'
import { getTranslations } from 'next-intl/server'

import { DataExportCard } from './data-export-card'
import { PasswordForm } from './password-form'
import { SessionsList } from './sessions-list'
import { TwoFactorCard } from './two-factor-card'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('security')
  return { title: t('title') }
}

export default async function SecurityPage({
  searchParams,
}: {
  searchParams: Promise<{ export?: string }>
}) {
  const [security, params] = await Promise.all([getSecurity(), searchParams])

  return (
    <div className="space-y-6">
      <PasswordForm />
      <TwoFactorCard enabled={security.two_factor_enabled} />
      <SessionsList sessions={security.sessions} />
      <DataExportCard status={params.export} />
    </div>
  )
}
