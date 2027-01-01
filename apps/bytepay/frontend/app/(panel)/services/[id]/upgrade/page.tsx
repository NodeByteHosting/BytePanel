import type { Metadata } from 'next'
import { notFound, redirect } from 'next/navigation'

import {
  getService,
  getUpgradeOptions,
  parseId,
} from '@/packages/core/lib/server/client-area'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { UpgradeForm } from './upgrade-form'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('services.upgrade')
  return { title: t('title') }
}

export default async function UpgradePage({ params }: Props) {
  const id = parseId((await params).id)
  if (!id) notFound()

  const [service, t] = await Promise.all([
    getService(id),
    getTranslations('services.upgrade'),
  ])
  if (!service.upgradable) redirect(`/services/${id}`)

  const options = await getUpgradeOptions(id)

  return (
    <div className="mx-auto max-w-4xl space-y-6">
      <PageHeader
        back={{ href: `/services/${id}`, label: service.label }}
        title={t('title')}
        description={t('subtitle')}
      />
      <UpgradeForm serviceId={id} initial={options} />
    </div>
  )
}
