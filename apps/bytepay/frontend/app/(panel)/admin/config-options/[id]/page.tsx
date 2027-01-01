import type { Metadata } from 'next'
import { notFound } from 'next/navigation'

import { can } from '@/packages/core/lib/permissions'
import {
  getAdminConfigOption,
  getAdminConfigOptionOptions,
  requireAdmin,
} from '@/packages/core/lib/server/admin'
import { parseId } from '@/packages/core/lib/server/client-area'
import { DeleteButton } from '@/packages/ui/components/admin/delete-button'
import { PageHeader } from '@/packages/ui/components/panel/page-header'
import { getTranslations } from 'next-intl/server'

import { deleteConfigOptionAction } from '../../config-actions'
import { ConfigOptionEditor } from '../config-option-editor'

type Props = { params: Promise<{ id: string }> }

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const id = parseId((await params).id)
  return id ? { title: (await getAdminConfigOption(id)).name } : {}
}

export default async function ConfigOptionPage({ params }: Props) {
  const admin = await requireAdmin('admin.config_options.viewAny')
  const id = parseId((await params).id)
  if (!id) notFound()

  const [option, options, t] = await Promise.all([
    getAdminConfigOption(id),
    getAdminConfigOptionOptions(),
    getTranslations('admin.configOptions'),
  ])

  return (
    <>
      <PageHeader
        back={{ href: '/admin/config-options', label: t('title') }}
        title={option.name}
        description={t('usedBy', { count: option.services_count })}
        actions={
          can(admin, 'admin.config_options.delete') &&
          option.services_count === 0 && (
            <DeleteButton
              action={deleteConfigOptionAction.bind(null, option.id)}
              title={t('deleteTitle', { name: option.name })}
              description={t('deleteConfirm')}
              redirectTo="/admin/config-options"
            />
          )
        }
      />
      <ConfigOptionEditor
        option={option}
        options={options}
        canSave={can(admin, 'admin.config_options.update')}
      />
    </>
  )
}
