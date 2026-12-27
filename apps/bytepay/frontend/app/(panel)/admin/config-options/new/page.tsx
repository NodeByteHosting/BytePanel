import type { Metadata } from 'next'

import {
  getAdminConfigOptionOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { ConfigOptionEditor } from '../config-option-editor'

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('admin.configOptions')
  return { title: t('new') }
}

export default async function NewConfigOptionPage() {
  await requireAdmin('admin.config_options.create')
  const [options, t] = await Promise.all([
    getAdminConfigOptionOptions(),
    getTranslations('admin.configOptions'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/config-options', label: t('title') }}
        title={t('new')}
        description={t('newHint')}
      />
      <ConfigOptionEditor option={null} options={options} canSave />
    </>
  )
}
